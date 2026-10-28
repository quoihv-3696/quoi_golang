package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func createStaff(t *testing.T, db *gorm.DB, email string, departmentID *uint) *models.StaffAccount {
	t.Helper()
	s := &models.StaffAccount{Email: email, PasswordHash: "x", FullName: "Cán bộ " + email, Role: models.RoleStaff,
		Status: models.AccountActive, DepartmentID: departmentID}
	if err := db.Create(s).Error; err != nil {
		t.Fatal(err)
	}
	return s
}

func TestStaffAccountRepository_FindLoadsDepartment(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewStaffAccountRepository(db)
	ctx := context.Background()
	dept := &models.Department{Code: "TP", Name: "Phòng Tư pháp"}
	if err := db.Create(dept).Error; err != nil {
		t.Fatal(err)
	}
	withDept := createStaff(t, db, "can.bo@dvc.local", &dept.ID)
	noDept := createStaff(t, db, "chua.co.phong@dvc.local", nil)

	got, err := repo.FindByEmail(ctx, " Can.Bo@DVC.local ")
	if err != nil || got.ID != withDept.ID {
		t.Fatalf("FindByEmail không phân biệt hoa thường = %+v, %v", got, err)
	}
	if got.Department == nil || got.Department.Name != "Phòng Tư pháp" {
		t.Errorf("phải nạp kèm phòng ban, được %+v", got.Department)
	}
	got, err = repo.FindByID(ctx, noDept.ID)
	if err != nil || got.Department != nil {
		t.Errorf("cán bộ chưa thuộc phòng ban: %+v, department = %+v, err = %v", got, got.Department, err)
	}
	if err := db.Delete(&models.StaffAccount{ID: withDept.ID}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := repo.FindByEmail(ctx, "can.bo@dvc.local"); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("cán bộ đã xóa mềm: err = %v, muốn ErrNotFound", err)
	}
	if _, err := repo.FindByID(ctx, 999999); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("id không có: err = %v, muốn ErrNotFound", err)
	}
}

func TestStaffAccountRepository_UpdatePasswordAndLastLogin(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewStaffAccountRepository(db)
	ctx := context.Background()
	s := createStaff(t, db, "doi.mk@dvc.local", nil)
	if err := db.Model(s).Update("must_change_password", true).Error; err != nil {
		t.Fatal(err)
	}

	// Có phần micro giây: token ghi mốc này (pwv), đọc lại từ DB phải khớp đúng tới µs.
	at := time.Date(2026, 10, 28, 9, 0, 0, 123_456_000, time.UTC)
	if err := repo.UpdatePassword(ctx, s.ID, "x", "hash-moi", at); err != nil {
		t.Fatal(err)
	}
	// Hash cũ không còn đúng (request khác đã đổi trước): không ghi đè.
	if err := repo.UpdatePassword(ctx, s.ID, "x", "hash-khac", at.Add(time.Second)); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("đổi bằng hash cũ đã hết hiệu lực: err = %v, muốn ErrNotFound", err)
	}
	if err := repo.UpdateLastLogin(ctx, s.ID, at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	got, err := repo.FindByID(ctx, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.PasswordHash != "hash-moi" || got.MustChangePassword || got.PasswordChangedAt == nil || !got.PasswordChangedAt.Equal(at) {
		t.Errorf("sau UpdatePassword: hash = %q, must_change = %v, password_changed_at = %v", got.PasswordHash, got.MustChangePassword, got.PasswordChangedAt)
	}
	if got.LastLoginAt == nil || !got.LastLoginAt.Equal(at.Add(time.Minute)) {
		t.Errorf("last_login_at = %v", got.LastLoginAt)
	}
}

func TestCitizenRepository_UpdatePassword(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewCitizenRepository(db)
	ctx := context.Background()
	c := newCitizen("001090000140")
	c.MustChangePassword = true
	if err := repo.Create(ctx, c); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 10, 28, 9, 0, 0, 123_456_000, time.UTC)
	if err := repo.UpdatePassword(ctx, c.ID, "x", "hash-moi", at); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpdatePassword(ctx, c.ID, "x", "hash-khac", at.Add(time.Second)); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("đổi bằng hash cũ đã hết hiệu lực: err = %v, muốn ErrNotFound", err)
	}
	got, err := repo.FindByID(ctx, c.ID)
	if err != nil || got.PasswordHash != "hash-moi" || got.MustChangePassword || got.PasswordChangedAt == nil || !got.PasswordChangedAt.Equal(at) {
		t.Errorf("sau UpdatePassword: %+v, err = %v", got, err)
	}
}
