package services_test

import (
	"testing"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/formschema"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

type serviceTypeFixture struct {
	db         *gorm.DB
	categories *services.ServiceCategoryService
	svc        *services.ServiceTypeService
	assignees  *services.ServiceAssignmentService
	admin      *models.StaffAccount
	category   *models.ServiceCategory
	department *models.Department
}

func newServiceTypeFixture(t *testing.T) serviceTypeFixture {
	t.Helper()
	db := testutil.DB(t)
	store := repository.NewServiceTypeStore(db)
	activity := services.NewActivityLogService(repository.NewActivityLogRepository(db))
	category := &models.ServiceCategory{Code: "CT", Name: "Cư trú"}
	if err := db.Create(category).Error; err != nil {
		t.Fatal(err)
	}
	return serviceTypeFixture{db: db, categories: services.NewServiceCategoryService(store, activity, nil),
		svc: services.NewServiceTypeService(store, activity, nil), assignees: services.NewServiceAssignmentService(store, activity),
		admin: testutil.Staff(t, db, "admin@dvc.local", models.RoleSuperAdmin, nil), category: category,
		department: testutil.Department(t, db, "CAP")}
}

// request trả yêu cầu tạo dịch vụ hợp lệ thuộc nhóm / phòng ban của fixture.
func (f serviceTypeFixture) request(code string) dto.ServiceTypeRequest {
	return dto.ServiceTypeRequest{Code: code, Name: "Dịch vụ " + code, CategoryID: f.category.ID, DepartmentID: f.department.ID,
		ProcessingTimeDays: 3, Fee: 20000, IsActive: true, FormFields: []formschema.Field{
			{Key: "address", Label: "Địa chỉ", Type: formschema.TypeText, Required: true},
			{Key: "proof", Label: "Giấy tờ", Type: formschema.TypeFile, Required: true, Multiple: true},
		}}
}

// freshService trả yêu cầu sửa kèm updated_at hiện tại của dịch vụ, như UI vừa tải lại trang.
func freshService(t *testing.T, db *gorm.DB, id uint, req dto.ServiceTypeRequest) dto.UpdateServiceTypeRequest {
	t.Helper()
	var s models.ServiceType
	db.Unscoped().Limit(1).Find(&s, id)
	return dto.UpdateServiceTypeRequest{ServiceTypeRequest: req, UpdatedAt: &s.UpdatedAt}
}

// logCount đếm dòng activity log theo action và đối tượng.
func logCount(t *testing.T, db *gorm.DB, action string, entityID uint) int64 {
	t.Helper()
	var n int64
	db.Model(&models.ActivityLog{}).Where("action = ? AND entity_id = ?", action, entityID).Count(&n)
	return n
}
