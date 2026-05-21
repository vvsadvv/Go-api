package repository

import (
	"context"

	"gorm.io/gorm"

	"org-structure-api/internal/domain"
)

type OrganizationRepository interface {
	CreateDepartment(ctx context.Context, department *domain.Department) error
	CreateEmployee(ctx context.Context, employee *domain.Employee) error
	GetDepartmentByID(ctx context.Context, id uint) (*domain.Department, error)
	DepartmentExists(ctx context.Context, id uint) (bool, error)
	DepartmentNameExists(ctx context.Context, parentID *uint, name string, excludeID *uint) (bool, error)
	ListEmployeesByDepartmentID(ctx context.Context, departmentID uint) ([]domain.Employee, error)
	ListChildDepartments(ctx context.Context, parentID uint) ([]domain.Department, error)
	IsDescendant(ctx context.Context, ancestorID, candidateID uint) (bool, error)
	UpdateDepartment(ctx context.Context, department *domain.Department) error
	DeleteDepartmentCascade(ctx context.Context, id uint) error
	DeleteDepartmentReassign(ctx context.Context, id uint, parentID *uint, targetDepartmentID uint) error
}

type GormOrganizationRepository struct {
	db *gorm.DB
}

func NewOrganizationRepository(db *gorm.DB) *GormOrganizationRepository {
	return &GormOrganizationRepository{db: db}
}

func (r *GormOrganizationRepository) CreateDepartment(ctx context.Context, department *domain.Department) error {
	return r.db.WithContext(ctx).Create(department).Error
}

func (r *GormOrganizationRepository) CreateEmployee(ctx context.Context, employee *domain.Employee) error {
	return r.db.WithContext(ctx).Create(employee).Error
}

func (r *GormOrganizationRepository) GetDepartmentByID(ctx context.Context, id uint) (*domain.Department, error) {
	var department domain.Department
	if err := r.db.WithContext(ctx).First(&department, id).Error; err != nil {
		return nil, err
	}

	return &department, nil
}

func (r *GormOrganizationRepository) DepartmentExists(ctx context.Context, id uint) (bool, error) {
	var count int64
	if err := r.db.WithContext(ctx).Model(&domain.Department{}).Where("id = ?", id).Count(&count).Error; err != nil {
		return false, err
	}

	return count > 0, nil
}

func (r *GormOrganizationRepository) DepartmentNameExists(ctx context.Context, parentID *uint, name string, excludeID *uint) (bool, error) {
	query := r.db.WithContext(ctx).Model(&domain.Department{}).Where("LOWER(name) = LOWER(?)", name)
	if parentID == nil {
		query = query.Where("parent_id IS NULL")
	} else {
		query = query.Where("parent_id = ?", *parentID)
	}
	if excludeID != nil {
		query = query.Where("id <> ?", *excludeID)
	}

	var count int64
	if err := query.Count(&count).Error; err != nil {
		return false, err
	}

	return count > 0, nil
}

func (r *GormOrganizationRepository) ListEmployeesByDepartmentID(ctx context.Context, departmentID uint) ([]domain.Employee, error) {
	var employees []domain.Employee
	if err := r.db.WithContext(ctx).
		Where("department_id = ?", departmentID).
		Order("full_name ASC, created_at ASC").
		Find(&employees).Error; err != nil {
		return nil, err
	}

	return employees, nil
}

func (r *GormOrganizationRepository) ListChildDepartments(ctx context.Context, parentID uint) ([]domain.Department, error) {
	var departments []domain.Department
	if err := r.db.WithContext(ctx).
		Where("parent_id = ?", parentID).
		Order("name ASC, id ASC").
		Find(&departments).Error; err != nil {
		return nil, err
	}

	return departments, nil
}

func (r *GormOrganizationRepository) IsDescendant(ctx context.Context, ancestorID, candidateID uint) (bool, error) {
	type result struct {
		Found bool
	}

	var value result
	err := r.db.WithContext(ctx).Raw(`
		WITH RECURSIVE subtree AS (
			SELECT id, parent_id
			FROM departments
			WHERE parent_id = ?

			UNION ALL

			SELECT d.id, d.parent_id
			FROM departments d
			INNER JOIN subtree s ON d.parent_id = s.id
		)
		SELECT EXISTS(SELECT 1 FROM subtree WHERE id = ?) AS found
	`, ancestorID, candidateID).Scan(&value).Error
	if err != nil {
		return false, err
	}

	return value.Found, nil
}

func (r *GormOrganizationRepository) UpdateDepartment(ctx context.Context, department *domain.Department) error {
	return r.db.WithContext(ctx).Save(department).Error
}

func (r *GormOrganizationRepository) DeleteDepartmentCascade(ctx context.Context, id uint) error {
	return r.db.WithContext(ctx).Delete(&domain.Department{}, id).Error
}

func (r *GormOrganizationRepository) DeleteDepartmentReassign(ctx context.Context, id uint, parentID *uint, targetDepartmentID uint) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&domain.Employee{}).
			Where("department_id = ?", id).
			Update("department_id", targetDepartmentID).Error; err != nil {
			return err
		}

		if err := tx.Model(&domain.Department{}).
			Where("parent_id = ?", id).
			Update("parent_id", parentID).Error; err != nil {
			return err
		}

		return tx.Delete(&domain.Department{}, id).Error
	})
}
