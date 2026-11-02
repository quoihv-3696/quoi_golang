package services_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// newProfileFixture tạo 2 công dân (an là người đang đăng nhập, binh là người khác) và service hồ sơ.
func newProfileFixture(t *testing.T) (accountAdminFixture, *services.CitizenProfileService, *models.Citizen, *models.Citizen) {
	t.Helper()
	f := newAccountAdminFixture(t)
	ctx := context.Background()
	an, err := f.citizens.Create(ctx, validCitizen(nil))
	if err != nil {
		t.Fatal(err)
	}
	binh, err := f.citizens.Create(ctx, validCitizen(func(r *dto.RegisterCitizenRequest) {
		r.CitizenIDNumber, r.Email, r.Phone = "001090000456", "binh@example.com", "0987654321"
	}))
	if err != nil {
		t.Fatal(err)
	}
	activity := services.NewActivityLogService(repository.NewActivityLogRepository(f.db))
	return f, services.NewCitizenProfileService(repository.NewCitizenStore(f.db), activity), an, binh
}

// profileUpdate là yêu cầu sửa hồ sơ hợp lệ của công dân id (updated_at hiện tại); edit đổi trường.
func profileUpdate(t *testing.T, f accountAdminFixture, id uint, edit func(*dto.UpdateProfileRequest)) dto.UpdateProfileRequest {
	t.Helper()
	req := dto.UpdateProfileRequest{UpdateCitizenRequest: citizenUpdate(t, f.db, id, nil)}
	if edit != nil {
		edit(&req)
	}
	return req
}

// asCitizen là ctx của request đã qua middleware công dân: activity log lấy người thực hiện từ đây.
func asCitizen(c *models.Citizen) context.Context {
	return auth.WithActor(context.Background(), auth.Actor{Type: models.ActorCitizen, ID: c.ID, Name: c.FullName})
}

func TestCitizenProfileGet_CountsAndRecentApplications(t *testing.T) {
	f, profiles, an, binh := newProfileFixture(t)
	service := testutil.ServiceType(t, f.db, "KS", f.dept.ID)
	for range 6 {
		a := testutil.Application(t, f.db, service, nil, false)
		f.db.Model(a).Update("citizen_id", an.ID)
	}
	deleted := testutil.Application(t, f.db, service, nil, false)
	f.db.Model(deleted).Update("citizen_id", an.ID)
	f.db.Delete(deleted)

	p, err := profiles.Get(context.Background(), an)
	if err != nil {
		t.Fatal(err)
	}
	if p.Citizen.ID != an.ID || p.ApplicationsCount != 6 || len(p.RecentApplications) != 5 {
		t.Errorf("hồ sơ: id %d, %d hồ sơ, %d gần đây; muốn %d, 6, 5", p.Citizen.ID, p.ApplicationsCount,
			len(p.RecentApplications), an.ID)
	}
	if p, err := profiles.Get(context.Background(), binh); err != nil || p.ApplicationsCount != 0 || len(p.RecentApplications) != 0 {
		t.Errorf("công dân chưa nộp hồ sơ: %+v, %v", p, err)
	}
}

func TestCitizenProfileUpdate_SavesOwnProfileAndLogsCitizenAsActor(t *testing.T) {
	f, profiles, an, _ := newProfileFixture(t)
	req := profileUpdate(t, f, an.ID, func(r *dto.UpdateProfileRequest) {
		r.FullName, r.Address, r.Email, r.Phone = " Nguyễn Văn Ân ", ptr(" Số 1 "), " An.Moi@Example.com ", "+84 912 000 111"
		r.CitizenIDNumber = ptr(" 001090000123 ") // gửi đúng CCCD cũ thì bỏ qua
	})
	p, err := profiles.Update(asCitizen(an), an, req)
	if err != nil {
		t.Fatal(err)
	}
	got := reloadCitizen(t, f.db, an.ID)
	if got.FullName != "Nguyễn Văn Ân" || got.Email != "an.moi@example.com" || got.Phone != "0912000111" ||
		got.Address == nil || *got.Address != "Số 1" || got.CitizenIDNumber != "001090000123" {
		t.Errorf("lưu sai: %+v", got)
	}
	if p.Citizen.FullName != got.FullName || !p.Citizen.UpdatedAt.Equal(got.UpdatedAt) {
		t.Errorf("trả về không phải bản vừa lưu: %+v", p.Citizen)
	}

	var logs []models.ActivityLog
	f.db.Where("action = ? AND entity_id = ?", models.ActionCitizenUpdate, an.ID).Find(&logs)
	if len(logs) != 1 || logs[0].ActorID == nil || *logs[0].ActorID != an.ID || *logs[0].ActorType != models.ActorCitizen {
		t.Fatalf("log citizen.update phải có người thực hiện là chính công dân: %+v", logs)
	}
	noPasswordInLogs(t, f.db, an.CitizenIDNumber) // log chỉ có CCCD đã che

	// CCCD rỗng (client gửi cả ô trống) coi như không gửi.
	blankID := profileUpdate(t, f, an.ID, func(r *dto.UpdateProfileRequest) { r.CitizenIDNumber = ptr(" ") })
	if _, err := profiles.Update(asCitizen(an), an, blankID); err != nil {
		t.Errorf("CCCD rỗng: %v; muốn bỏ qua", err)
	}
}

// Lỗi đọc hồ sơ đã nộp (phần đi kèm bản trả về) phải xảy ra trước khi lưu: lưu rồi mới lỗi thì client nhận 500 cho
// lần sửa đã lưu, gửi lại với updated_at cũ thành 409 stale_update.
func TestCitizenProfileUpdate_ReadFailureSavesNothing(t *testing.T) {
	f, profiles, an, _ := newProfileFixture(t)
	boom := errors.New("không đọc được hồ sơ đã nộp")
	err := f.db.Callback().Query().Before("gorm:query").Register("test:fail_applications", func(db *gorm.DB) {
		if db.Statement.Table == "applications" {
			_ = db.AddError(boom)
		}
	})
	if err != nil {
		t.Fatal(err)
	}

	req := profileUpdate(t, f, an.ID, func(r *dto.UpdateProfileRequest) { r.FullName = "Tên mới" })
	if _, err := profiles.Update(asCitizen(an), an, req); !errors.Is(err, boom) {
		t.Fatalf("err = %v; muốn lỗi đọc hồ sơ đã nộp", err)
	}
	if got := reloadCitizen(t, f.db, an.ID); got.FullName == "Tên mới" {
		t.Error("báo lỗi nhưng vẫn lưu họ tên mới")
	}
	if n := logCount(t, f.db, models.ActionCitizenUpdate, an.ID); n != 0 {
		t.Errorf("báo lỗi nhưng vẫn ghi citizen.update %d lần", n)
	}
}

func TestCitizenProfileUpdate_RejectsCitizenIDChangeStaleAndDuplicates(t *testing.T) {
	f, profiles, an, _ := newProfileFixture(t)
	ctx := asCitizen(an)
	before := reloadCitizen(t, f.db, an.ID)

	// Đổi CCCD → 422 cùng các lỗi khác, không lưu gì.
	_, err := profiles.Update(ctx, an, profileUpdate(t, f, an.ID, func(r *dto.UpdateProfileRequest) {
		r.CitizenIDNumber, r.Email, r.FullName = ptr("001090000999"), "sai", "Tên mới"
	}))
	wantFields(t, "đổi CCCD", wantAppErr(t, err, 422).Fields, "citizen_id_number", "email")
	if got := reloadCitizen(t, f.db, an.ID); got.FullName != before.FullName || got.CitizenIDNumber != before.CitizenIDNumber {
		t.Errorf("422 vẫn lưu: %+v", got)
	}

	// Thiếu updated_at → 422; updated_at cũ → 409 stale_update với thông báo cho chính công dân.
	_, err = profiles.Update(ctx, an, profileUpdate(t, f, an.ID, func(r *dto.UpdateProfileRequest) { r.UpdatedAt = nil }))
	wantFields(t, "thiếu updated_at", wantAppErr(t, err, 422).Fields, "updated_at")
	stale := profileUpdate(t, f, an.ID, nil)
	if _, err := profiles.Update(ctx, an, stale); err != nil {
		t.Fatal(err)
	}
	if appErr := wantStale(t, func() error { _, err := profiles.Update(ctx, an, stale); return err }()); !strings.Contains(appErr.Message, "của bạn") {
		t.Errorf("thông báo stale = %q; muốn lời nhắn cho chính công dân", appErr.Message)
	}

	// Email / SĐT của người khác → 409 conflict đúng ô.
	_, err = profiles.Update(ctx, an, profileUpdate(t, f, an.ID, func(r *dto.UpdateProfileRequest) { r.Email = "BINH@example.com" }))
	wantFields(t, "trùng email", wantConflict(t, err).Fields, "email")
	_, err = profiles.Update(ctx, an, profileUpdate(t, f, an.ID, func(r *dto.UpdateProfileRequest) { r.Phone = "0987 654 321" }))
	wantFields(t, "trùng SĐT", wantConflict(t, err).Fields, "phone")
	if n := logCount(t, f.db, models.ActionCitizenUpdate, an.ID); n != 1 {
		t.Errorf("chỉ lần sửa thành công được ghi log; có %d", n)
	}
}
