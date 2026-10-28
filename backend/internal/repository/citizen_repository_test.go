package repository_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func newCitizen(cccd string) *models.Citizen {
	return &models.Citizen{
		CitizenIDNumber: cccd, PasswordHash: "x", FullName: "Nguyễn Văn An",
		DateOfBirth: time.Date(1990, 5, 20, 0, 0, 0, 0, time.UTC), Gender: models.GenderMale,
		PermanentAddress: "Hà Nội", Phone: "09" + cccd[4:], Email: "c" + cccd + "@example.com", EmailNotifications: true,
		Status: models.AccountActive,
	}
}

func TestCitizenRepository_CreateFindAndDuplicate(t *testing.T) {
	repo := repository.NewCitizenRepository(testutil.DB(t))
	ctx := context.Background()

	c := newCitizen("001090000123")
	if err := repo.Create(ctx, c); err != nil || c.ID == 0 {
		t.Fatalf("Create: id = %d, err = %v", c.ID, err)
	}
	got, err := repo.FindByCitizenIDNumber(ctx, "001090000123")
	if err != nil || got.ID != c.ID {
		t.Fatalf("FindByCitizenIDNumber = %+v, %v", got, err)
	}
	if _, err := repo.FindByID(ctx, c.ID); err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if err := repo.Create(ctx, newCitizen("001090000123")); !errors.Is(err, repository.ErrDuplicate) {
		t.Errorf("CCCD trùng: err = %v, muốn ErrDuplicate", err)
	}
	if _, err := repo.FindByCitizenIDNumber(ctx, "001090000999"); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("CCCD không có: err = %v, muốn ErrNotFound", err)
	}
}

// Tài khoản đã xóa mềm không đăng nhập được, và số CCCD của nó được đăng ký lại.
func TestCitizenRepository_SkipsSoftDeleted(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewCitizenRepository(db)
	ctx := context.Background()
	c := newCitizen("001090000124")
	if err := repo.Create(ctx, c); err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&models.Citizen{ID: c.ID}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := repo.FindByID(ctx, c.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("FindByID bản đã xóa: err = %v, muốn ErrNotFound", err)
	}
	if _, err := repo.FindByCitizenIDNumber(ctx, "001090000124"); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("FindByCitizenIDNumber bản đã xóa: err = %v, muốn ErrNotFound", err)
	}
	if err := repo.Create(ctx, newCitizen("001090000124")); err != nil {
		t.Errorf("đăng ký lại CCCD của tài khoản đã xóa: %v", err)
	}
}

func TestCitizenRepository_UpdateLastLogin(t *testing.T) {
	repo := repository.NewCitizenRepository(testutil.DB(t))
	ctx := context.Background()
	c := newCitizen("001090000125")
	if err := repo.Create(ctx, c); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 10, 27, 8, 0, 0, 0, time.UTC)
	if err := repo.UpdateLastLogin(ctx, c.ID, at); err != nil {
		t.Fatal(err)
	}
	got, err := repo.FindByID(ctx, c.ID)
	if err != nil || got.LastLoginAt == nil || !got.LastLoginAt.Equal(at) {
		t.Errorf("last_login_at = %v, err = %v; muốn %v", got.LastLoginAt, err, at)
	}
}

// FindTakenContacts so giống unique index: email không phân biệt hoa thường, bỏ qua bản đã xóa.
func TestCitizenRepository_FindTakenContacts(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewCitizenRepository(db)
	ctx := context.Background()
	owner, second, deleted := newCitizen("001090000126"), newCitizen("001090000127"), newCitizen("001090000128")
	for _, c := range []*models.Citizen{owner, second, deleted} {
		if err := repo.Create(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Delete(&models.Citizen{ID: deleted.ID}).Error; err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name                 string
		number, email, phone string
		want                 repository.TakenContacts
	}{
		{"không trùng", "001090000999", "moi@example.com", "0900000000", repository.TakenContacts{}},
		{"trùng CCCD", owner.CitizenIDNumber, "moi@example.com", "0900000000", repository.TakenContacts{CitizenIDNumber: true}},
		{"trùng email khác hoa thường", "001090000999", strings.ToUpper(owner.Email), "0900000000", repository.TakenContacts{Email: true}},
		{"trùng SĐT", "001090000999", "moi@example.com", owner.Phone, repository.TakenContacts{Phone: true}},
		{"trùng cả ba ở hai tài khoản", second.CitizenIDNumber, owner.Email, owner.Phone,
			repository.TakenContacts{CitizenIDNumber: true, Email: true, Phone: true}},
		{"tài khoản đã xóa không giữ thông tin", deleted.CitizenIDNumber, deleted.Email, deleted.Phone, repository.TakenContacts{}},
	}
	for _, tc := range cases {
		if got, err := repo.FindTakenContacts(ctx, tc.number, tc.email, tc.phone); err != nil || got != tc.want {
			t.Errorf("%s: %+v, %v; muốn %+v", tc.name, got, err, tc.want)
		}
	}

	// Lớp chặn cuối khi hai request đăng ký cùng lúc: unique index trả ErrDuplicate cho email / SĐT trùng.
	dupEmail, dupPhone := newCitizen("001090000129"), newCitizen("001090000130")
	dupEmail.Email, dupPhone.Phone = strings.ToUpper(owner.Email), owner.Phone
	for _, c := range []*models.Citizen{dupEmail, dupPhone} {
		if err := repo.Create(ctx, c); !errors.Is(err, repository.ErrDuplicate) {
			t.Errorf("tạo %s trùng: err = %v, muốn ErrDuplicate", c.CitizenIDNumber, err)
		}
	}
}
