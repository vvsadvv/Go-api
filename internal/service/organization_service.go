package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"org-structure-api/internal/domain"
	"org-structure-api/internal/repository"
)

const (
	deleteModeCascade  = "cascade"
	deleteModeReassign = "reassign"
	maxDepth           = 5
)

type OrganizationService interface {
	CreateDepartment(ctx context.Context, input CreateDepartmentInput) (*domain.Department, error)
	CreateEmployee(ctx context.Context, input CreateEmployeeInput) (*domain.Employee, error)
	GetDepartmentTree(ctx context.Context, input GetDepartmentTreeInput) (*DepartmentNode, error)
	UpdateDepartment(ctx context.Context, input UpdateDepartmentInput) (*domain.Department, error)
	DeleteDepartment(ctx context.Context, input DeleteDepartmentInput) error
}

type CreateDepartmentInput struct {
	Name     string
	ParentID *uint
}

type CreateEmployeeInput struct {
	DepartmentID uint
	FullName     string
	Position     string
	HiredAt      *string
}

type GetDepartmentTreeInput struct {
	DepartmentID     uint
	Depth            int
	IncludeEmployees bool
}

type UpdateDepartmentInput struct {
	DepartmentID uint
	Name         *string
	ParentIDSet  bool
	ParentID     *uint
}

type DeleteDepartmentInput struct {
	DepartmentID           uint
	Mode                   string
	ReassignToDepartmentID *uint
}

type DepartmentNode struct {
	Department domain.Department
	Employees  []domain.Employee
	Children   []DepartmentNode
}

type organizationService struct {
	repo repository.OrganizationRepository
}

func NewOrganizationService(repo repository.OrganizationRepository) OrganizationService {
	return &organizationService{repo: repo}
}

func (s *organizationService) CreateDepartment(ctx context.Context, input CreateDepartmentInput) (*domain.Department, error) {
	name, err := validateName(input.Name, "department_name")
	if err != nil {
		return nil, err
	}

	if input.ParentID != nil {
		exists, err := s.repo.DepartmentExists(ctx, *input.ParentID)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, domain.NewNotFound("department_not_found", "parent department was not found")
		}
	}

	duplicate, err := s.repo.DepartmentNameExists(ctx, input.ParentID, name, nil)
	if err != nil {
		return nil, err
	}
	if duplicate {
		return nil, domain.NewConflict("duplicate_department_name", "department name must be unique within the same parent")
	}

	department := &domain.Department{
		Name:     name,
		ParentID: input.ParentID,
	}

	if err := s.repo.CreateDepartment(ctx, department); err != nil {
		return nil, translateRepositoryError(err, "department name must be unique within the same parent")
	}

	return department, nil
}

func (s *organizationService) CreateEmployee(ctx context.Context, input CreateEmployeeInput) (*domain.Employee, error) {
	fullName, err := validateName(input.FullName, "full_name")
	if err != nil {
		return nil, err
	}

	position, err := validateName(input.Position, "position")
	if err != nil {
		return nil, err
	}

	exists, err := s.repo.DepartmentExists(ctx, input.DepartmentID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, domain.NewNotFound("department_not_found", "department was not found")
	}

	var hiredAt *time.Time
	if input.HiredAt != nil {
		parsed, err := time.Parse("2006-01-02", strings.TrimSpace(*input.HiredAt))
		if err != nil {
			return nil, domain.NewBadRequest("invalid_hired_at", "hired_at must be in YYYY-MM-DD format")
		}
		hiredAt = &parsed
	}

	employee := &domain.Employee{
		DepartmentID: input.DepartmentID,
		FullName:     fullName,
		Position:     position,
		HiredAt:      hiredAt,
	}

	if err := s.repo.CreateEmployee(ctx, employee); err != nil {
		return nil, translateRepositoryError(err, "failed to create employee")
	}

	return employee, nil
}

func (s *organizationService) GetDepartmentTree(ctx context.Context, input GetDepartmentTreeInput) (*DepartmentNode, error) {
	if input.Depth < 0 || input.Depth > maxDepth {
		return nil, domain.NewBadRequest("invalid_depth", "depth must be between 0 and 5")
	}

	department, err := s.repo.GetDepartmentByID(ctx, input.DepartmentID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.NewNotFound("department_not_found", "department was not found")
		}
		return nil, err
	}

	return s.buildTree(ctx, *department, input.Depth, input.IncludeEmployees)
}

func (s *organizationService) UpdateDepartment(ctx context.Context, input UpdateDepartmentInput) (*domain.Department, error) {
	department, err := s.repo.GetDepartmentByID(ctx, input.DepartmentID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.NewNotFound("department_not_found", "department was not found")
		}
		return nil, err
	}

	newName := department.Name
	if input.Name != nil {
		validated, err := validateName(*input.Name, "department_name")
		if err != nil {
			return nil, err
		}
		newName = validated
	}

	newParentID := department.ParentID
	if input.ParentIDSet {
		if input.ParentID != nil && *input.ParentID == input.DepartmentID {
			return nil, domain.NewConflict("department_cycle", "department cannot be parent of itself")
		}

		if input.ParentID != nil {
			exists, err := s.repo.DepartmentExists(ctx, *input.ParentID)
			if err != nil {
				return nil, err
			}
			if !exists {
				return nil, domain.NewNotFound("department_not_found", "new parent department was not found")
			}

			descendant, err := s.repo.IsDescendant(ctx, input.DepartmentID, *input.ParentID)
			if err != nil {
				return nil, err
			}
			if descendant {
				return nil, domain.NewConflict("department_cycle", "cannot move a department into its own subtree")
			}
		}

		newParentID = input.ParentID
	}

	duplicate, err := s.repo.DepartmentNameExists(ctx, newParentID, newName, &input.DepartmentID)
	if err != nil {
		return nil, err
	}
	if duplicate {
		return nil, domain.NewConflict("duplicate_department_name", "department name must be unique within the same parent")
	}

	department.Name = newName
	department.ParentID = newParentID

	if err := s.repo.UpdateDepartment(ctx, department); err != nil {
		return nil, translateRepositoryError(err, "department update conflicts with existing data")
	}

	return department, nil
}

func (s *organizationService) DeleteDepartment(ctx context.Context, input DeleteDepartmentInput) error {
	department, err := s.repo.GetDepartmentByID(ctx, input.DepartmentID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.NewNotFound("department_not_found", "department was not found")
		}
		return err
	}

	switch input.Mode {
	case deleteModeCascade:
		return translateRepositoryError(s.repo.DeleteDepartmentCascade(ctx, input.DepartmentID), "failed to delete department")
	case deleteModeReassign:
		if input.ReassignToDepartmentID == nil {
			return domain.NewBadRequest("missing_reassign_target", "reassign_to_department_id is required when mode=reassign")
		}
		if *input.ReassignToDepartmentID == input.DepartmentID {
			return domain.NewBadRequest("invalid_reassign_target", "reassign target must be different from the deleted department")
		}

		exists, err := s.repo.DepartmentExists(ctx, *input.ReassignToDepartmentID)
		if err != nil {
			return err
		}
		if !exists {
			return domain.NewNotFound("department_not_found", "reassign target department was not found")
		}

		return translateRepositoryError(
			s.repo.DeleteDepartmentReassign(ctx, input.DepartmentID, department.ParentID, *input.ReassignToDepartmentID),
			"department reassign conflicts with existing sibling department names",
		)
	default:
		return domain.NewBadRequest("invalid_delete_mode", "mode must be one of: cascade, reassign")
	}
}

func (s *organizationService) buildTree(ctx context.Context, department domain.Department, depth int, includeEmployees bool) (*DepartmentNode, error) {
	node := &DepartmentNode{
		Department: department,
		Children:   make([]DepartmentNode, 0),
	}

	if includeEmployees {
		employees, err := s.repo.ListEmployeesByDepartmentID(ctx, department.ID)
		if err != nil {
			return nil, err
		}
		node.Employees = employees
	}

	if depth == 0 {
		return node, nil
	}

	children, err := s.repo.ListChildDepartments(ctx, department.ID)
	if err != nil {
		return nil, err
	}

	for _, child := range children {
		childNode, err := s.buildTree(ctx, child, depth-1, includeEmployees)
		if err != nil {
			return nil, err
		}
		node.Children = append(node.Children, *childNode)
	}

	return node, nil
}

func translateRepositoryError(err error, fallbackMessage string) error {
	if err == nil {
		return nil
	}

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.NewNotFound("record_not_found", "requested record was not found")
	}

	lower := strings.ToLower(err.Error())
	switch {
	case strings.Contains(lower, "duplicate key"),
		strings.Contains(lower, "unique constraint"),
		strings.Contains(lower, "unique failed"):
		return domain.NewConflict("unique_constraint_violation", fallbackMessage)
	case strings.Contains(lower, "foreign key"):
		return domain.NewConflict("foreign_key_violation", "operation violates a foreign key constraint")
	default:
		return fmt.Errorf("repository error: %w", err)
	}
}

func validateName(value string, field string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", domain.NewBadRequest(field+"_required", field+" must not be empty")
	}

	if len([]rune(trimmed)) > 200 {
		return "", domain.NewBadRequest(field+"_too_long", field+" must be between 1 and 200 characters")
	}

	return trimmed, nil
}
