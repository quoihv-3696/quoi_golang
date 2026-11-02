package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func seedCitizen(t *testing.T, db *gorm.DB, number, name, email, phone string) *models.Citizen {
	t.Helper()
	c := &models.Citizen{CitizenIDNumber: number, PasswordHash: "x", FullName: name,
		DateOfBirth: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Gender: models.GenderMale, PermanentAddress: "Hà Nội",
		Phone: phone, Email: email, Status: models.AccountActive}
	if err := db.Create(c).Error; err != nil {
		t.Fatal(err)
	}
	return c
}

func citizenIDs(rows []models.Citizen) map[uint]bool {
	ids := map[uint]bool{}
	for _, r := range rows {
		ids[r.ID] = true
	}
	return ids
}

func TestCitizenRepository_ListFiltersAndSearch(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewCitizenRepository(db)
	ctx := context.Background()
	an := seedCitizen(t, db, "001090000001", "Nguyễn Văn Ân", "an@example.com", "0911000001")
	binh := seedCitizen(t, db, "001090000002", "Trần Thị Bình", "binh@example.com", "0911000002")
	percent := seedCitizen(t, db, "001090000003", "Lê 100% Cảnh", "canh_x@example.com", "0911000003")
	db.Model(binh).Update("status", models.AccountLocked)
	deleted := seedCitizen(t, db, "001090000004", "Đã Xóa An", "xoa@example.com", "0911000004")
	db.Delete(deleted)

	cases := []struct {
		name   string
		filter repository.CitizenFilter
		want   []uint
	}{
		{"không lọc, bỏ qua đã xóa", repository.CitizenFilter{}, []uint{an.ID, binh.ID, percent.ID}},
		{"theo trạng thái", repository.CitizenFilter{Status: models.AccountLocked}, []uint{binh.ID}},
		{"tên không dấu, không phân biệt hoa thường", repository.CitizenFilter{Q: "nguyen van an"}, []uint{an.ID}},
		{"tên có dấu", repository.CitizenFilter{Q: "TRẦN thị"}, []uint{binh.ID}},
		{"CCCD", repository.CitizenFilter{Q: "0010900000"}, []uint{an.ID, binh.ID, percent.ID}},
		{"email", repository.CitizenFilter{Q: "binh@"}, []uint{binh.ID}},
		{"SĐT", repository.CitizenFilter{Q: "0911000003"}, []uint{percent.ID}},
		{"% là ký tự thường", repository.CitizenFilter{Q: "100%"}, []uint{percent.ID}},
		{"_ là ký tự thường", repository.CitizenFilter{Q: "nh_x"}, []uint{percent.ID}},
		{"% đơn lẻ không khớp tất cả", repository.CitizenFilter{Q: "%%"}, nil},
		{"trạng thái và từ khóa", repository.CitizenFilter{Status: models.AccountActive, Q: "binh"}, nil},
	}
	for _, tc := range cases {
		rows, total, err := repo.List(ctx, tc.filter, pagination.Page{Page: 1, Size: 20})
		got := citizenIDs(rows)
		if err != nil || total != int64(len(tc.want)) || len(got) != len(tc.want) {
			t.Errorf("%s: %d dòng, total %d, err %v; muốn %d", tc.name, len(rows), total, err, len(tc.want))
			continue
		}
		for _, id := range tc.want {
			if !got[id] {
				t.Errorf("%s: thiếu công dân %d", tc.name, id)
			}
		}
	}
	rows, total, _ := repo.List(ctx, repository.CitizenFilter{}, pagination.Page{Page: 2, Size: 2})
	if len(rows) != 1 || total != 3 {
		t.Errorf("trang 2 size 2 = %d dòng, total %d; muốn 1 và 3", len(rows), total)
	}
}

func TestCitizenRepository_AdminWrites(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewCitizenRepository(db)
	ctx := context.Background()
	a := seedCitizen(t, db, "001090000001", "An", "an@example.com", "0911000001")
	b := seedCitizen(t, db, "001090000002", "Bình", "binh@example.com", "0911000002")

	taken, err := repo.TakenContactsByOthers(ctx, "BINH@example.com", "0911000001", a.ID)
	if err != nil || !taken.Email || taken.Phone {
		t.Errorf("trùng email của người khác, SĐT của chính mình = %+v, %v", taken, err)
	}
	b.Email = "an@example.com"
	if err := repo.UpdateProfile(ctx, b); !errors.Is(err, repository.ErrDuplicate) {
		t.Errorf("UpdateProfile trùng email = %v; muốn ErrDuplicate", err)
	}

	orig, _ := repo.FindByID(ctx, a.ID)
	if err := repo.SetStatus(ctx, a.ID, models.AccountLocked, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := repo.FindByID(ctx, a.ID); got.Status != models.AccountLocked || got.PasswordChangedAt != nil {
		t.Errorf("khóa: status = %s, password_changed_at = %v; muốn locked, nil", got.Status, got.PasswordChangedAt)
	}
	revoked := time.Now().Truncate(time.Microsecond)
	if err := repo.SetStatus(ctx, a.ID, models.AccountActive, &revoked); err != nil {
		t.Fatal(err)
	}
	if got, _ := repo.FindByID(ctx, a.ID); got.Status != models.AccountActive || got.PasswordChangedAt == nil || !got.PasswordChangedAt.Equal(revoked) {
		t.Errorf("mở khóa: status = %s, password_changed_at = %v; muốn active, %v", got.Status, got.PasswordChangedAt, revoked)
	}
	at := time.Now().Truncate(time.Microsecond)
	if err := repo.ResetPassword(ctx, a.ID, "hash-moi", at); err != nil {
		t.Fatal(err)
	}
	got, _ := repo.FindByID(ctx, a.ID)
	if got.PasswordHash != "hash-moi" || !got.MustChangePassword || got.PasswordChangedAt == nil || !got.PasswordChangedAt.Equal(at) {
		t.Errorf("sau ResetPassword: %+v", got)
	}
	if err := repo.UpdatePassword(ctx, a.ID, "hash-moi", "hash-tu-doi", at.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpdateLastLogin(ctx, a.ID, at); err != nil {
		t.Fatal(err)
	}
	// updated_at là phiên bản hồ sơ cho khóa lạc quan của PUT: khóa / mở khóa / mật khẩu / đăng nhập không được đổi nó.
	if got, _ := repo.FindByID(ctx, a.ID); got.PasswordHash != "hash-tu-doi" || !got.UpdatedAt.Equal(orig.UpdatedAt) {
		t.Errorf("hash = %s, updated_at đổi từ %v thành %v sau khóa / mở khóa / mật khẩu / đăng nhập", got.PasswordHash, orig.UpdatedAt, got.UpdatedAt)
	}

	if err := repo.SoftDelete(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.FindByID(ctx, a.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("đã xóa mà vẫn thấy: %v", err)
	}
	for name, err := range map[string]error{
		"SetStatus":     repo.SetStatus(ctx, a.ID, models.AccountActive, nil),
		"ResetPassword": repo.ResetPassword(ctx, a.ID, "h", at),
		"SoftDelete":    repo.SoftDelete(ctx, a.ID),
	} {
		if !errors.Is(err, repository.ErrNotFound) {
			t.Errorf("%s trên bản đã xóa = %v; muốn ErrNotFound", name, err)
		}
	}
	// Email / SĐT của bản đã xóa dùng lại được.
	if taken, _ := repo.TakenContactsByOthers(ctx, "an@example.com", "0911000001", b.ID); taken.Email || taken.Phone {
		t.Errorf("bản đã xóa vẫn tính là trùng: %+v", taken)
	}
}

func TestApplicationRepository_CitizenCounts(t *testing.T) {
	db := testutil.DB(t)
	apps := repository.NewApplicationRepository(db)
	dept := testutil.Department(t, db, "TP")
	service := testutil.ServiceType(t, db, "KS", dept.ID)
	open := testutil.Application(t, db, service, nil, false)
	closed := testutil.Application(t, db, service, nil, true)
	// Hồ sơ thứ hai của cùng công dân với hồ sơ đã đóng.
	second := testutil.Application(t, db, service, nil, true)
	db.Model(second).Update("citizen_id", closed.CitizenID)

	ctx := context.Background()
	if n, err := apps.CountUnreturnedByCitizen(ctx, open.CitizenID); err != nil || n != 1 {
		t.Errorf("chưa đóng của công dân có hồ sơ mở = %d, %v; muốn 1", n, err)
	}
	if n, _ := apps.CountUnreturnedByCitizen(ctx, closed.CitizenID); n != 0 {
		t.Errorf("công dân chỉ có hồ sơ đã đóng = %d; muốn 0", n)
	}
	if n, _ := apps.CountByCitizen(ctx, closed.CitizenID); n != 2 {
		t.Errorf("tổng hồ sơ = %d; muốn 2", n)
	}
}
