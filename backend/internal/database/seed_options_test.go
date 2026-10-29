package database_test

import (
	"context"
	"strings"
	"sync"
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

// Nhiều instance khởi động cùng lúc đều seed super admin: chỉ một bản ghi được tạo, không instance nào lỗi.
func TestSeed_ConcurrentStartupsCreateOneSuperAdmin(t *testing.T) {
	db := testutil.DB(t)
	opts := database.SeedOptions{SuperAdmin: database.SuperAdmin{Email: "admin@dvc.local", Password: "a-strong-secret-123"}}
	const instances = 6
	errs := make(chan error, instances)
	var wg sync.WaitGroup
	for range instances {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := database.Seed(context.Background(), db, opts)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("Seed đồng thời lỗi: %v", err)
		}
	}
	var n int64
	db.Model(&models.StaffAccount{}).Where("role = ?", models.RoleSuperAdmin).Count(&n)
	if n != 1 {
		t.Errorf("có %d super admin, muốn đúng 1", n)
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

// Phòng ban xóa mềm vẫn tính là DB đã có dữ liệu: khởi động lại với SEED_DEMO không seed lại (tài khoản demo còn đó
// → trùng email).
func TestSeed_DemoSkipsWhenOnlySoftDeletedDepartmentsRemain(t *testing.T) {
	db := testutil.DB(t)
	dept := testutil.Department(t, db, "OLD")
	if err := db.Delete(dept).Error; err != nil {
		t.Fatal(err)
	}
	res, err := database.Seed(context.Background(), db, database.SeedOptions{Demo: true})
	if err != nil || res.DemoSeeded {
		t.Errorf("Seed = %+v, %v; muốn không seed demo", res, err)
	}
}
