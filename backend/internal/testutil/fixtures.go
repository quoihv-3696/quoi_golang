package testutil

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// Dữ liệu mẫu dùng chung cho test repository / service / API (phòng ban, cán bộ, dịch vụ, hồ sơ).

// Department tạo phòng ban mã code, tên "Phòng <code>".
func Department(t *testing.T, db *gorm.DB, code string) *models.Department {
	t.Helper()
	d := &models.Department{Code: code, Name: "Phòng " + code}
	mustCreate(t, db, d)
	return d
}

// Staff tạo cán bộ (mật khẩu không dùng được để đăng nhập) với role, thuộc phòng departmentID (nil = chưa thuộc phòng).
func Staff(t *testing.T, db *gorm.DB, email string, role models.StaffRole, departmentID *uint) *models.StaffAccount {
	t.Helper()
	s := &models.StaffAccount{Email: email, PasswordHash: "x", FullName: "Cán bộ " + email, Role: role,
		Status: models.AccountActive, DepartmentID: departmentID}
	mustCreate(t, db, s)
	return s
}

// ServiceType tạo dịch vụ đang bật của phòng ban (kèm lĩnh vực riêng).
func ServiceType(t *testing.T, db *gorm.DB, code string, departmentID uint) *models.ServiceType {
	t.Helper()
	category := &models.ServiceCategory{Code: "C-" + code, Name: "Lĩnh vực " + code}
	mustCreate(t, db, category)
	s := &models.ServiceType{Code: code, Name: "Dịch vụ " + code, CategoryID: category.ID, DepartmentID: departmentID,
		ProcessingTimeDays: 3, IsActive: true}
	mustCreate(t, db, s)
	return s
}

var fixtureSeq atomic.Int64

// Application tạo hồ sơ của dịch vụ giao cho assigneeID (nil = chưa giao); returned = đã trả kết quả (đã đóng).
func Application(t *testing.T, db *gorm.DB, service *models.ServiceType, assigneeID *uint, returned bool) *models.Application {
	t.Helper()
	n := fixtureSeq.Add(1)
	citizen := &models.Citizen{CitizenIDNumber: fmt.Sprintf("0019%08d", n), PasswordHash: "x", FullName: "Công dân mẫu",
		DateOfBirth: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Gender: models.GenderMale, PermanentAddress: "Hà Nội",
		Phone: fmt.Sprintf("0919%07d", n), Email: fmt.Sprintf("fixture%d@example.com", n), Status: models.AccountActive}
	mustCreate(t, db, citizen)
	now := time.Now()
	a := &models.Application{Code: models.FormatApplicationCode(now, 900000+n), CitizenID: citizen.ID,
		ServiceTypeID: service.ID, DepartmentID: service.DepartmentID, AssigneeID: assigneeID, SubmittedAt: now}
	if returned {
		a.Status, a.DecidedAt, a.ReturnedAt = models.StatusApproved, &now, &now
	}
	mustCreate(t, db, a)
	return a
}

// Assign gán cán bộ phụ trách dịch vụ.
func Assign(t *testing.T, db *gorm.DB, staffID, serviceID uint) {
	t.Helper()
	mustCreate(t, db, &models.ServiceAssignment{StaffAccountID: staffID, ServiceTypeID: serviceID})
}

func mustCreate(t *testing.T, db *gorm.DB, value any) {
	t.Helper()
	if err := db.Create(value).Error; err != nil {
		t.Fatal(err)
	}
}

// History ghi một dòng lịch sử cho hồ sơ lúc at; staffID nil = công dân thao tác, recipientID là người nhận (forward /
// tự giao lúc nộp). Người gọi tự giữ cho dòng ghi đúng ràng buộc chk_application_histories_*.
func History(t *testing.T, db *gorm.DB, app *models.Application, staffID, recipientID *uint, action models.HistoryAction, at time.Time) {
	t.Helper()
	mustCreate(t, db, &models.ApplicationHistory{ApplicationID: app.ID, StaffAccountID: staffID, RecipientID: recipientID,
		Action: action, CreatedAt: at})
}
