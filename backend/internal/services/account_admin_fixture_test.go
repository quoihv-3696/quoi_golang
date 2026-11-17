package services_test

import (
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

type accountAdminFixture struct {
	db       *gorm.DB
	citizens *services.CitizenAdminService
	staff    *services.StaffAccountAdminService
	admin    *models.StaffAccount
	dept     *models.Department
}

func newAccountAdminFixture(t *testing.T) accountAdminFixture {
	t.Helper()
	db := testutil.DB(t)
	activity := services.NewActivityLogService(repository.NewActivityLogRepository(db))
	return accountAdminFixture{db: db,
		citizens: services.NewCitizenAdminService(repository.NewCitizenStore(db), activity, nil, newTestRevoker(db)),
		staff:    services.NewStaffAccountAdminService(repository.NewDepartmentStore(db), activity, nil, newTestRevoker(db)),
		admin:    testutil.Staff(t, db, "admin@dvc.local", models.RoleSuperAdmin, nil),
		dept:     testutil.Department(t, db, "TP")}
}

// validCitizen là yêu cầu tạo công dân hợp lệ; edit đổi trường để làm sai / trùng.
func validCitizen(edit func(*dto.RegisterCitizenRequest)) dto.RegisterCitizenRequest {
	req := dto.RegisterCitizenRequest{CitizenIDNumber: "001090000123", Password: "mat-khau-tam", FullName: " Nguyễn Văn An ",
		DateOfBirth: "1990-05-20", Gender: "male", PermanentAddress: "Hà Nội", Phone: "0912 345 678", Email: " An@Example.COM "}
	if edit != nil {
		edit(&req)
	}
	return req
}

// citizenUpdate là yêu cầu sửa hợp lệ kèm updated_at hiện tại của công dân, như UI vừa tải lại trang.
func citizenUpdate(t *testing.T, db *gorm.DB, id uint, edit func(*dto.UpdateCitizenRequest)) dto.UpdateCitizenRequest {
	t.Helper()
	var c models.Citizen
	if err := db.Unscoped().First(&c, id).Error; err != nil {
		t.Fatal(err)
	}
	req := dto.UpdateCitizenRequest{FullName: "Nguyễn Văn Ân", DateOfBirth: "1990-05-20", Gender: "male",
		PermanentAddress: "Hà Nội", Phone: "0912345678", Email: "an@example.com", UpdatedAt: &c.UpdatedAt}
	if edit != nil {
		edit(&req)
	}
	return req
}

// validStaff là yêu cầu tạo cán bộ hợp lệ thuộc phòng dept; edit đổi trường.
func (f accountAdminFixture) validStaff(edit func(*dto.CreateStaffAccountRequest)) dto.CreateStaffAccountRequest {
	req := dto.CreateStaffAccountRequest{Email: " Nam@DVC.local ", Password: "mat-khau-tam", FullName: " Trần Văn Nam ",
		Role: "staff", Phone: ptr("0912 345 678"), DepartmentID: &f.dept.ID}
	if edit != nil {
		edit(&req)
	}
	return req
}

// staffUpdate là yêu cầu sửa giữ nguyên thông tin của cán bộ (kèm updated_at hiện tại); edit đổi trường.
func staffUpdate(t *testing.T, db *gorm.DB, id uint, edit func(*dto.UpdateStaffAccountRequest)) dto.UpdateStaffAccountRequest {
	t.Helper()
	var s models.StaffAccount
	if err := db.Unscoped().First(&s, id).Error; err != nil {
		t.Fatal(err)
	}
	req := dto.UpdateStaffAccountRequest{FullName: s.FullName, Role: string(s.Role), Phone: s.Phone, Address: s.Address,
		DepartmentID: s.DepartmentID, UpdatedAt: &s.UpdatedAt}
	if edit != nil {
		edit(&req)
	}
	return req
}

// wantFields đòi lỗi appErr có đúng các ô fields.
func wantFields(t *testing.T, name string, got map[string]string, fields ...string) {
	t.Helper()
	if len(got) != len(fields) {
		t.Errorf("%s: fields = %v; muốn đúng %v", name, got, fields)
		return
	}
	for _, field := range fields {
		if got[field] == "" {
			t.Errorf("%s: thiếu lỗi ở %s: %v", name, field, got)
		}
	}
}

// noPasswordInLogs đòi không dòng activity log nào chứa chuỗi secret.
func noPasswordInLogs(t *testing.T, db *gorm.DB, secret string) {
	t.Helper()
	var logs []models.ActivityLog
	db.Find(&logs)
	for _, l := range logs {
		if strings.Contains(l.Description, secret) {
			t.Errorf("activity log %q lộ mật khẩu", l.Description)
		}
	}
}

func reloadCitizen(t *testing.T, db *gorm.DB, id uint) models.Citizen {
	t.Helper()
	var c models.Citizen
	if err := db.Unscoped().First(&c, id).Error; err != nil {
		t.Fatal(err)
	}
	return c
}

func reloadStaff(t *testing.T, db *gorm.DB, id uint) models.StaffAccount {
	t.Helper()
	var s models.StaffAccount
	if err := db.Unscoped().First(&s, id).Error; err != nil {
		t.Fatal(err)
	}
	return s
}
