package services_test

import (
	"context"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestCitizenAdminCreate_ValidatesEachField(t *testing.T) {
	f := newAccountAdminFixture(t)
	cases := []struct {
		name  string
		edit  func(*dto.RegisterCitizenRequest)
		field string
	}{
		{"CCCD 9 số", func(r *dto.RegisterCitizenRequest) { r.CitizenIDNumber = "123456789" }, "citizen_id_number"},
		{"mật khẩu ngắn", func(r *dto.RegisterCitizenRequest) { r.Password = "1234567" }, "password"},
		{"mật khẩu quá 72 byte", func(r *dto.RegisterCitizenRequest) { r.Password = strings.Repeat("a", 73) }, "password"},
		{"họ tên rỗng", func(r *dto.RegisterCitizenRequest) { r.FullName = "  " }, "full_name"},
		{"email sai", func(r *dto.RegisterCitizenRequest) { r.Email = "khong-phai-email" }, "email"},
		{"SĐT sai", func(r *dto.RegisterCitizenRequest) { r.Phone = "12345" }, "phone"},
		{"giới tính sai", func(r *dto.RegisterCitizenRequest) { r.Gender = "x" }, "gender"},
		{"ngày sinh tương lai", func(r *dto.RegisterCitizenRequest) { r.DateOfBirth = "2999-01-01" }, "date_of_birth"},
		{"địa chỉ thường trú rỗng", func(r *dto.RegisterCitizenRequest) { r.PermanentAddress = "" }, "permanent_address"},
	}
	for _, tc := range cases {
		_, err := f.citizens.Create(context.Background(), validCitizen(tc.edit))
		wantFields(t, tc.name, wantAppErr(t, err, 422).Fields, tc.field)
	}
	var n int64
	f.db.Model(&models.Citizen{}).Count(&n)
	if n != 0 {
		t.Errorf("dữ liệu sai vẫn tạo %d công dân", n)
	}
}

func TestCitizenAdminCreate_NormalizesMustChangePasswordAndLogs(t *testing.T) {
	f := newAccountAdminFixture(t)
	ctx := context.Background()
	c, err := f.citizens.Create(ctx, validCitizen(nil))
	if err != nil {
		t.Fatal(err)
	}
	got := reloadCitizen(t, f.db, c.ID)
	if got.Email != "an@example.com" || got.Phone != "0912345678" || got.FullName != "Nguyễn Văn An" {
		t.Errorf("chưa chuẩn hóa: %+v", got)
	}
	if !got.MustChangePassword || got.Status != models.AccountActive || got.PasswordHash == "" || got.PasswordHash == "mat-khau-tam" {
		t.Errorf("must_change_password / status / hash sai: %+v", got)
	}
	if logCount(t, f.db, models.ActionCitizenCreate, c.ID) != 1 {
		t.Error("tạo công dân phải ghi citizen.create")
	}
	noPasswordInLogs(t, f.db, "mat-khau-tam")
	noPasswordInLogs(t, f.db, got.CitizenIDNumber) // log chỉ có CCCD đã che (ERD activity_logs.description)

	// Trùng từng ô như đăng ký: 409 theo ô, hoa thường và dạng +84 cũng tính.
	cases := map[string]func(*dto.RegisterCitizenRequest){
		"citizen_id_number": func(r *dto.RegisterCitizenRequest) { r.Email, r.Phone = "b@example.com", "0987654321" },
		"email": func(r *dto.RegisterCitizenRequest) {
			r.CitizenIDNumber, r.Phone, r.Email = "001090000456", "0987654321", "AN@example.com"
		},
		"phone": func(r *dto.RegisterCitizenRequest) {
			r.CitizenIDNumber, r.Email, r.Phone = "001090000456", "b@example.com", "+84 912 345 678"
		},
	}
	for field, edit := range cases {
		_, err := f.citizens.Create(context.Background(), validCitizen(edit))
		wantFields(t, "trùng "+field, wantAppErr(t, err, 409).Fields, field)
	}
}

func TestCitizenAdminList_ValidatesQuery(t *testing.T) {
	f := newAccountAdminFixture(t)
	page := pagination.Page{Page: 1, Size: 20}
	for _, q := range []dto.CitizenListQuery{{Status: "banned"}, {Q: "a\x00"}, {Q: strings.Repeat("a", 256)}} {
		_, _, err := f.citizens.List(context.Background(), q, page)
		wantAppErr(t, err, 422)
	}
	if _, _, err := f.citizens.List(context.Background(), dto.CitizenListQuery{Status: "locked", Q: "An"}, page); err != nil {
		t.Errorf("bộ lọc hợp lệ: %v", err)
	}
}

func TestCitizenAdminUpdate_OptimisticLockAndDuplicates(t *testing.T) {
	f := newAccountAdminFixture(t)
	ctx := context.Background()
	a, err := f.citizens.Create(ctx, validCitizen(nil))
	if err != nil {
		t.Fatal(err)
	}
	b, err := f.citizens.Create(ctx, validCitizen(func(r *dto.RegisterCitizenRequest) {
		r.CitizenIDNumber, r.Email, r.Phone = "001090000456", "binh@example.com", "0987654321"
	}))
	if err != nil {
		t.Fatal(err)
	}

	// Gửi lại đúng email / SĐT của chính mình là hợp lệ; CCCD không đổi.
	req := citizenUpdate(t, f.db, a.ID, func(r *dto.UpdateCitizenRequest) { r.FullName = "Nguyễn Văn Ân"; r.Address = ptr("Số 1") })
	got, err := f.citizens.Update(ctx, a.ID, req)
	if err != nil || got.FullName != "Nguyễn Văn Ân" || got.Address == nil || got.CitizenIDNumber != "001090000123" {
		t.Fatalf("sửa hợp lệ: %+v, %v", got, err)
	}
	if logCount(t, f.db, models.ActionCitizenUpdate, a.ID) != 1 {
		t.Error("sửa công dân phải ghi citizen.update")
	}
	// updated_at cũ (đã bị sửa ở nơi khác) → 409; thiếu → 422.
	_, err = f.citizens.Update(ctx, a.ID, req)
	if appErr := wantStale(t, err); !strings.Contains(appErr.Message, "Công dân vừa được sửa ở nơi khác") {
		t.Errorf("thông báo stale cho admin = %q", appErr.Message)
	}
	noStamp := citizenUpdate(t, f.db, a.ID, func(r *dto.UpdateCitizenRequest) { r.UpdatedAt = nil })
	_, err = f.citizens.Update(ctx, a.ID, noStamp)
	wantFields(t, "thiếu updated_at", wantAppErr(t, err, 422).Fields, "updated_at")

	// Email / SĐT của người khác → 409 đúng ô; sai dữ liệu → 422.
	_, err = f.citizens.Update(ctx, a.ID, citizenUpdate(t, f.db, a.ID, func(r *dto.UpdateCitizenRequest) { r.Email = "BINH@example.com" }))
	wantFields(t, "trùng email", wantAppErr(t, err, 409).Fields, "email")
	_, err = f.citizens.Update(ctx, a.ID, citizenUpdate(t, f.db, a.ID, func(r *dto.UpdateCitizenRequest) { r.Phone = "+84 987 654 321" }))
	wantFields(t, "trùng SĐT", wantAppErr(t, err, 409).Fields, "phone")
	_, err = f.citizens.Update(ctx, a.ID, citizenUpdate(t, f.db, a.ID, func(r *dto.UpdateCitizenRequest) { r.Email = "sai"; r.Gender = "z" }))
	wantFields(t, "sai dữ liệu", wantAppErr(t, err, 422).Fields, "email", "gender")
	_, err = f.citizens.Update(ctx, 9999, citizenUpdate(t, f.db, b.ID, nil))
	wantAppErr(t, err, 404)
}

func TestCitizenAdminLockUnlockResetDelete(t *testing.T) {
	f := newAccountAdminFixture(t)
	ctx := context.Background()
	c, _ := f.citizens.Create(ctx, validCitizen(nil))

	if err := f.citizens.Lock(ctx, c.ID); err != nil || reloadCitizen(t, f.db, c.ID).Status != models.AccountLocked {
		t.Fatalf("khóa: %v", err)
	}
	if err := f.citizens.Lock(ctx, c.ID); err != nil || logCount(t, f.db, models.ActionCitizenLock, c.ID) != 1 {
		t.Errorf("khóa lần hai phải không làm gì thêm và không ghi log lần nữa: %v", err)
	}
	if err := f.citizens.Unlock(ctx, c.ID); err != nil || reloadCitizen(t, f.db, c.ID).Status != models.AccountActive {
		t.Fatalf("mở khóa: %v", err)
	}
	wantAppErr(t, f.citizens.Lock(ctx, 9999), 404)

	f.db.Model(c).Update("must_change_password", false)
	before := reloadCitizen(t, f.db, c.ID)
	wantFields(t, "mật khẩu yếu", wantAppErr(t, f.citizens.ResetPassword(ctx, c.ID, dto.ResetPasswordRequest{Password: "123"}), 422).Fields, "password")
	if err := f.citizens.ResetPassword(ctx, c.ID, dto.ResetPasswordRequest{Password: "mat-khau-moi-1"}); err != nil {
		t.Fatal(err)
	}
	after := reloadCitizen(t, f.db, c.ID)
	if after.PasswordHash == before.PasswordHash || !after.MustChangePassword || after.PasswordChangedAt == nil {
		t.Errorf("sau cấp lại mật khẩu: %+v", after)
	}
	if logCount(t, f.db, models.ActionCitizenPasswordReset, c.ID) != 1 {
		t.Error("cấp lại mật khẩu phải ghi citizen.password_reset")
	}
	noPasswordInLogs(t, f.db, "mat-khau-moi-1")
	wantAppErr(t, f.citizens.ResetPassword(ctx, 9999, dto.ResetPasswordRequest{Password: "mat-khau-moi-1"}), 404)
}

func TestCitizenAdminDelete_BlockedByUnreturnedApplicationsKeepsClosedOnes(t *testing.T) {
	f := newAccountAdminFixture(t)
	ctx := context.Background()
	service := testutil.ServiceType(t, f.db, "KS", f.dept.ID)
	open := testutil.Application(t, f.db, service, nil, false)
	closed := testutil.Application(t, f.db, service, nil, true)

	wantConflict(t, f.citizens.Delete(ctx, open.CitizenID))
	if reloadCitizen(t, f.db, open.CitizenID).DeletedAt.Valid {
		t.Error("còn hồ sơ chưa đóng mà vẫn bị xóa")
	}
	if err := f.citizens.Delete(ctx, closed.CitizenID); err != nil {
		t.Fatal(err)
	}
	if !reloadCitizen(t, f.db, closed.CitizenID).DeletedAt.Valid {
		t.Error("công dân chỉ còn hồ sơ đã đóng phải xóa mềm được")
	}
	var apps int64
	f.db.Model(&models.Application{}).Where("id = ?", closed.ID).Count(&apps)
	if apps != 1 {
		t.Error("xóa công dân không được xóa hồ sơ đã đóng")
	}
	if logCount(t, f.db, models.ActionCitizenDelete, closed.CitizenID) != 1 {
		t.Error("xóa công dân phải ghi citizen.delete")
	}
	wantAppErr(t, f.citizens.Delete(ctx, closed.CitizenID), 404)
	if _, _, _, err := f.citizens.Get(ctx, closed.CitizenID); err == nil {
		t.Error("công dân đã xóa không được xem")
	}
	_, total, openCount, err := f.citizens.Get(ctx, open.CitizenID)
	if err != nil || total != 1 || openCount != 1 {
		t.Errorf("Get đếm hồ sơ = %d / %d, %v; muốn 1 / 1", total, openCount, err)
	}
}
