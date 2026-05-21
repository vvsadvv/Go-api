package handler_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"org-structure-api/internal/domain"
	"org-structure-api/internal/handler"
	"org-structure-api/internal/repository"
	"org-structure-api/internal/service"
)

type departmentResponse struct {
	ID        uint      `json:"id"`
	Name      string    `json:"name"`
	ParentID  *uint     `json:"parent_id"`
	CreatedAt time.Time `json:"created_at"`
}

type employeeResponse struct {
	ID           uint      `json:"id"`
	DepartmentID uint      `json:"department_id"`
	FullName     string    `json:"full_name"`
	Position     string    `json:"position"`
	HiredAt      *string   `json:"hired_at"`
	CreatedAt    time.Time `json:"created_at"`
}

type departmentTreeResponse struct {
	Department departmentResponse       `json:"department"`
	Employees  *[]employeeResponse      `json:"employees"`
	Children   []departmentTreeResponse `json:"children"`
}

type errorEnvelope struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func TestUpdateDepartmentRejectsCycle(t *testing.T) {
	router := newTestRouter(t)

	root := createDepartment(t, router, map[string]any{
		"name": "Engineering",
	}, "/departments/")
	child := createDepartment(t, router, map[string]any{
		"name":      "Backend",
		"parent_id": root.ID,
	}, "/departments/")

	recorder := performJSONRequest(t, router, http.MethodPatch, "/departments/"+itoa(root.ID), map[string]any{
		"parent_id": child.ID,
	})

	require.Equal(t, http.StatusConflict, recorder.Code)

	var response errorEnvelope
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.Equal(t, "department_cycle", response.Error.Code)
}

func TestGetDepartmentReturnsEmployeesAndChildren(t *testing.T) {
	router := newTestRouter(t)

	root := createDepartment(t, router, map[string]any{
		"name": "Engineering",
	}, "/departments/")
	child := createDepartment(t, router, map[string]any{
		"name":      "Backend",
		"parent_id": root.ID,
	}, "/departments/")

	employeeRecorder := performJSONRequest(t, router, http.MethodPost, "/departments/"+itoa(root.ID)+"/employees/", map[string]any{
		"full_name": "Ivan Petrov",
		"position":  "Head of Engineering",
		"hired_at":  "2024-02-12",
	})
	require.Equal(t, http.StatusCreated, employeeRecorder.Code)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/departments/"+itoa(root.ID)+"?depth=1&include_employees=true", nil)
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)

	var response departmentTreeResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.Equal(t, root.ID, response.Department.ID)
	require.NotNil(t, response.Employees)
	require.Len(t, *response.Employees, 1)
	require.Equal(t, "Ivan Petrov", (*response.Employees)[0].FullName)
	require.Len(t, response.Children, 1)
	require.Equal(t, child.ID, response.Children[0].Department.ID)
	require.NotNil(t, response.Children[0].Employees)
	require.Len(t, *response.Children[0].Employees, 0)
}

func TestTrailingSlashEndpointsMatchSpecification(t *testing.T) {
	router := newTestRouter(t)

	department := createDepartment(t, router, map[string]any{
		"name": "Operations",
	}, "/departments/")

	recorder := performJSONRequest(t, router, http.MethodPost, "/departments/"+itoa(department.ID)+"/employees/", map[string]any{
		"full_name": "Anna Smirnova",
		"position":  "HR Partner",
	})

	require.Equal(t, http.StatusCreated, recorder.Code)
}

func newTestRouter(t *testing.T) http.Handler {
	t.Helper()

	dsn := "file:" + strings.ReplaceAll(t.Name(), "/", "_") + "?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)

	sqlDB, err := db.DB()
	require.NoError(t, err)

	_, err = sqlDB.Exec("PRAGMA foreign_keys = ON")
	require.NoError(t, err)

	require.NoError(t, db.AutoMigrate(&domain.Department{}, &domain.Employee{}))

	repo := repository.NewOrganizationRepository(db)
	svc := service.NewOrganizationService(repo)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	return handler.NewRouter(logger, svc)
}

func createDepartment(t *testing.T, router http.Handler, body map[string]any, path string) departmentResponse {
	t.Helper()

	recorder := performJSONRequest(t, router, http.MethodPost, path, body)
	require.Equal(t, http.StatusCreated, recorder.Code)

	var response departmentResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	return response
}

func performJSONRequest(t *testing.T, router http.Handler, method, path string, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()

	payload, err := json.Marshal(body)
	require.NoError(t, err)

	request := httptest.NewRequest(method, path, bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	return recorder
}

func itoa(value uint) string {
	return strconv.FormatUint(uint64(value), 10)
}
