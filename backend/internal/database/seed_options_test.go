package database_test

import (
	"context"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/database"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func hasWarning(warnings []string, fragment string) bool {
	for _, w := range warnings {
		if strings.Contains(w, fragment) {
			return true
		}
	}
	return false
}

// Dữ liệu demo có mật khẩu ai cũng biết nên phải bật rõ ràng, không tự seed trên DB trống.
func TestSeed_DemoIsOptIn(t *testing.T) {
	db := testutil.DB(t)
	res, err := database.Seed(context.Background(), db, database.SeedOptions{
		SuperAdmin: database.SuperAdmin{Email: "admin@dvc.local", Password: "a-strong-secret-123"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var departments, staff int64
	db.Model(&models.Department{}).Count(&departments)
	db.Model(&models.StaffAccount{}).Count(&staff)
	if res.DemoSeeded || departments != 0 || staff != 1 {
		t.Errorf("DemoSeeded = %v, phòng ban = %d, cán bộ = %d; muốn chỉ có super admin khi Demo tắt", res.DemoSeeded, departments, staff)
	}
	if len(res.Warnings) != 0 {
		t.Errorf("Warnings = %v, muốn rỗng khi super admin hợp lệ", res.Warnings)
	}
}

func TestSeed_WarnsWhenNoSuperAdminConfigured(t *testing.T) {
	db := testutil.DB(t)
	res, err := database.Seed(context.Background(), db, database.SeedOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !hasWarning(res.Warnings, "chưa có tài khoản quản trị") {
		t.Errorf("Warnings = %v, muốn cảnh báo chưa có super admin", res.Warnings)
	}
}

func TestSeed_WarnsWhenSuperAdminEmailBelongsToStaff(t *testing.T) {
	db := testutil.DB(t)
	staff := models.StaffAccount{Email: "admin@dvc.local", PasswordHash: "x", FullName: "Cán bộ", Role: models.RoleStaff,
		Status: models.AccountActive}
	if err := db.Create(&staff).Error; err != nil {
		t.Fatal(err)
	}
	res, err := database.Seed(context.Background(), db, database.SeedOptions{
		SuperAdmin: database.SuperAdmin{Email: "ADMIN@dvc.local", Password: "a-strong-secret-123"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.SuperAdminCreated || !hasWarning(res.Warnings, "đã thuộc tài khoản role staff") {
		t.Errorf("SuperAdminCreated = %v, Warnings = %v; muốn không tạo và cảnh báo email trùng", res.SuperAdminCreated, res.Warnings)
	}
}

// Email đã lưu khác hoa thường (vd. nhập tay / import) vẫn là cùng tài khoản: seed phải nhận ra để cảnh báo,
// không được đâm vào unique index lower(email).
func TestSeed_FindsExistingEmailIgnoringCase(t *testing.T) {
	db := testutil.DB(t)
	staff := models.StaffAccount{Email: "Admin@DVC.Local", PasswordHash: "x", FullName: "Cán bộ", Role: models.RoleStaff,
		Status: models.AccountActive}
	if err := db.Create(&staff).Error; err != nil {
		t.Fatal(err)
	}
	res, err := database.Seed(context.Background(), db, database.SeedOptions{
		SuperAdmin: database.SuperAdmin{Email: "admin@dvc.local", Password: "a-strong-secret-123"},
	})
	if err != nil {
		t.Fatalf("Seed lỗi = %v, muốn nhận ra email đã có (khác hoa thường) và chỉ cảnh báo", err)
	}
	if res.SuperAdminCreated || !hasWarning(res.Warnings, "đã thuộc tài khoản role staff") {
		t.Errorf("SuperAdminCreated = %v, Warnings = %v; muốn không tạo và cảnh báo email trùng", res.SuperAdminCreated, res.Warnings)
	}
}

func TestSeed_WarnsWhenSuperAdminPasswordIsWeak(t *testing.T) {
	db := testutil.DB(t)
	res, err := database.Seed(context.Background(), db, database.SeedOptions{
		SuperAdmin: database.SuperAdmin{Email: "admin@dvc.local", Password: "change-me-to-a-strong-password"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.SuperAdminCreated || !hasWarning(res.Warnings, "mật khẩu super admin yếu") {
		t.Errorf("SuperAdminCreated = %v, Warnings = %v; muốn vẫn tạo nhưng cảnh báo mật khẩu mẫu", res.SuperAdminCreated, res.Warnings)
	}
}
