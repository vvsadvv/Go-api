package handler

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"org-structure-api/internal/domain"
	"org-structure-api/internal/httpx"
	"org-structure-api/internal/service"
)

type Logger interface {
	Info(msg string, args ...any)
	Error(msg string, args ...any)
}

type Handler struct {
	service service.OrganizationService
}

type createDepartmentRequest struct {
	Name     string `json:"name"`
	ParentID *uint  `json:"parent_id"`
}

type createEmployeeRequest struct {
	FullName string  `json:"full_name"`
	Position string  `json:"position"`
	HiredAt  *string `json:"hired_at"`
}

type patchDepartmentRequest struct {
	Name     httpx.OptionalString `json:"name"`
	ParentID httpx.OptionalUint   `json:"parent_id"`
}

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
	Employees  *[]employeeResponse      `json:"employees,omitempty"`
	Children   []departmentTreeResponse `json:"children"`
}

func NewRouter(logger Logger, svc service.OrganizationService) http.Handler {
	handler := &Handler{
		service: svc,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /departments", handler.createDepartment)
	mux.HandleFunc("POST /departments/", handler.createDepartment)
	mux.HandleFunc("POST /departments/{id}/employees", handler.createEmployee)
	mux.HandleFunc("POST /departments/{id}/employees/", handler.createEmployee)
	mux.HandleFunc("GET /departments/{id}", handler.getDepartment)
	mux.HandleFunc("PATCH /departments/{id}", handler.updateDepartment)
	mux.HandleFunc("DELETE /departments/{id}", handler.deleteDepartment)

	loggerImpl, ok := logger.(*slog.Logger)
	if !ok {
		loggerImpl = slog.Default()
	}

	return httpx.LoggingMiddleware(loggerImpl, mux)
}

func (h *Handler) createDepartment(w http.ResponseWriter, r *http.Request) {
	var req createDepartmentRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}

	department, err := h.service.CreateDepartment(r.Context(), service.CreateDepartmentInput{
		Name:     req.Name,
		ParentID: req.ParentID,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, departmentToResponse(*department))
}

func (h *Handler) createEmployee(w http.ResponseWriter, r *http.Request) {
	departmentID, err := parsePathUint(r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	var req createEmployeeRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}

	employee, err := h.service.CreateEmployee(r.Context(), service.CreateEmployeeInput{
		DepartmentID: departmentID,
		FullName:     req.FullName,
		Position:     req.Position,
		HiredAt:      req.HiredAt,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, employeeToResponse(*employee))
}

func (h *Handler) getDepartment(w http.ResponseWriter, r *http.Request) {
	departmentID, err := parsePathUint(r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	depth := 1
	if rawDepth := strings.TrimSpace(r.URL.Query().Get("depth")); rawDepth != "" {
		parsedDepth, err := strconv.Atoi(rawDepth)
		if err != nil {
			httpx.WriteError(w, domain.NewBadRequest("invalid_depth", "depth must be an integer"))
			return
		}
		depth = parsedDepth
	}

	includeEmployees := true
	if rawInclude := strings.TrimSpace(r.URL.Query().Get("include_employees")); rawInclude != "" {
		parsedInclude, err := strconv.ParseBool(rawInclude)
		if err != nil {
			httpx.WriteError(w, domain.NewBadRequest("invalid_include_employees", "include_employees must be a boolean"))
			return
		}
		includeEmployees = parsedInclude
	}

	node, err := h.service.GetDepartmentTree(r.Context(), service.GetDepartmentTreeInput{
		DepartmentID:     departmentID,
		Depth:            depth,
		IncludeEmployees: includeEmployees,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, treeToResponse(*node, includeEmployees))
}

func (h *Handler) updateDepartment(w http.ResponseWriter, r *http.Request) {
	departmentID, err := parsePathUint(r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	var req patchDepartmentRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}

	var name *string
	if req.Name.Set {
		name = &req.Name.Value
	}

	department, err := h.service.UpdateDepartment(r.Context(), service.UpdateDepartmentInput{
		DepartmentID: departmentID,
		Name:         name,
		ParentIDSet:  req.ParentID.Set,
		ParentID:     req.ParentID.Value,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, departmentToResponse(*department))
}

func (h *Handler) deleteDepartment(w http.ResponseWriter, r *http.Request) {
	departmentID, err := parsePathUint(r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	mode := strings.TrimSpace(r.URL.Query().Get("mode"))
	rawReassign := strings.TrimSpace(r.URL.Query().Get("reassign_to_department_id"))

	var reassignTo *uint
	if rawReassign != "" {
		value, err := parsePathUint(rawReassign)
		if err != nil {
			httpx.WriteError(w, domain.NewBadRequest("invalid_reassign_target", "reassign_to_department_id must be a positive integer"))
			return
		}
		reassignTo = &value
	}

	if err := h.service.DeleteDepartment(r.Context(), service.DeleteDepartmentInput{
		DepartmentID:           departmentID,
		Mode:                   mode,
		ReassignToDepartmentID: reassignTo,
	}); err != nil {
		httpx.WriteError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func parsePathUint(value string) (uint, error) {
	parsed, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
	if err != nil || parsed == 0 {
		return 0, domain.NewBadRequest("invalid_id", "id must be a positive integer")
	}

	return uint(parsed), nil
}

func departmentToResponse(department domain.Department) departmentResponse {
	return departmentResponse{
		ID:        department.ID,
		Name:      department.Name,
		ParentID:  department.ParentID,
		CreatedAt: department.CreatedAt.UTC(),
	}
}

func employeeToResponse(employee domain.Employee) employeeResponse {
	var hiredAt *string
	if employee.HiredAt != nil {
		value := employee.HiredAt.Format("2006-01-02")
		hiredAt = &value
	}

	return employeeResponse{
		ID:           employee.ID,
		DepartmentID: employee.DepartmentID,
		FullName:     employee.FullName,
		Position:     employee.Position,
		HiredAt:      hiredAt,
		CreatedAt:    employee.CreatedAt.UTC(),
	}
}

func treeToResponse(node service.DepartmentNode, includeEmployees bool) departmentTreeResponse {
	response := departmentTreeResponse{
		Department: departmentToResponse(node.Department),
		Children:   make([]departmentTreeResponse, 0, len(node.Children)),
	}

	if includeEmployees {
		employees := make([]employeeResponse, 0, len(node.Employees))
		for _, employee := range node.Employees {
			employees = append(employees, employeeToResponse(employee))
		}
		response.Employees = &employees
	}

	for _, child := range node.Children {
		response.Children = append(response.Children, treeToResponse(child, includeEmployees))
	}

	return response
}
