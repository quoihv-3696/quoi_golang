package services_test

import (
	"context"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

func TestChangePassword_RejectsBadInputPerField(t *testing.T) {
	f := newStaffFixture(t)
	s := createStaffAccount(t, f.db, "can.bo@dvc.local", nil)
	ctx := context.Background()
	cases := []struct {
		name  string
		req   dto.ChangePasswordRequest
		field string
	}{
		{"sai mật khẩu hiện tại", dto.ChangePasswordRequest{CurrentPassword: "sai", NewPassword: "mat-khau-moi-manh"}, "current_password"},
		{"mật khẩu mới quá ngắn", dto.ChangePasswordRequest{CurrentPassword: "mat-khau-manh", NewPassword: "ngan"}, "new_password"},
		{"mật khẩu mới trùng mật khẩu cũ", dto.ChangePasswordRequest{CurrentPassword: "mat-khau-manh", NewPassword: "mat-khau-manh"}, "new_password"},
	}
	for _, tc := range cases {
		_, err := f.staffSvc.ChangePassword(ctx, s, tc.req)
		if appErr := wantAppErr(t, err, 422); appErr.Fields[tc.field] == "" {
			t.Errorf("%s: fields = %v, muốn lỗi ở %s", tc.name, appErr.Fields, tc.field)
		}
	}
}

func TestChangePassword_SavesAndIssuesNewToken(t *testing.T) {
	f := newStaffFixture(t)
	ctx := context.Background()
	s := createStaffAccount(t, f.db, "can.bo@dvc.local", func(s *models.StaffAccount) { s.MustChangePassword = true })

	res, err := f.staffSvc.ChangePassword(ctx, s, dto.ChangePasswordRequest{CurrentPassword: "mat-khau-manh", NewPassword: "mat-khau-moi-manh"})
	if err != nil {
		t.Fatal(err)
	}
	if id, _ := res.Claims.AccountID(); res.Claims.Type != auth.TokenStaff || id != s.ID {
		t.Errorf("token mới phải của cán bộ #%d (typ=staff), claims = %+v", s.ID, res.Claims)
	}
	var got models.StaffAccount
	if err := f.db.First(&got, s.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.MustChangePassword || got.PasswordChangedAt == nil || !auth.CheckPassword(got.PasswordHash, "mat-khau-moi-manh") {
		t.Errorf("sau khi đổi: must_change = %v, password_changed_at = %v", got.MustChangePassword, got.PasswordChangedAt)
	}
	if res.Claims.RevokedByPasswordChange(got.PasswordChangedAt) {
		t.Errorf("token mới phải mang đúng mốc vừa lưu: pwv = %d, password_changed_at = %v", res.Claims.PasswordVersion, got.PasswordChangedAt)
	}

	c, err := f.svc.Register(ctx, validRegister())
	if err != nil {
		t.Fatal(err)
	}
	cres, err := f.svc.ChangePassword(ctx, c, dto.ChangePasswordRequest{CurrentPassword: "mat-khau-manh", NewPassword: "mat-khau-moi-manh"})
	if err != nil || cres.Claims.Type != auth.TokenCitizen {
		t.Fatalf("công dân đổi mật khẩu: %+v, %v", cres, err)
	}
	if _, err := f.svc.Login(ctx, dto.LoginCitizenRequest{CitizenIDNumber: "001090000123", Password: "mat-khau-moi-manh"}, testIP); err != nil {
		t.Errorf("đăng nhập bằng mật khẩu mới: %v", err)
	}
}

// Mật khẩu mới quá yếu không phải lần thử mật khẩu: nhập nhiều lần không làm khóa chức năng đổi mật khẩu.
func TestChangePassword_InvalidNewPasswordDoesNotCount(t *testing.T) {
	f := newStaffFixture(t)
	s := createStaffAccount(t, f.db, "can.bo@dvc.local", nil)
	ctx := context.Background()
	for range auth.LoginMaxFailures + 2 {
		_, err := f.staffSvc.ChangePassword(ctx, s, dto.ChangePasswordRequest{CurrentPassword: "mat-khau-manh", NewPassword: "ngan"})
		wantAppErr(t, err, 422)
	}
	if _, err := f.staffSvc.ChangePassword(ctx, s, dto.ChangePasswordRequest{CurrentPassword: "mat-khau-manh", NewPassword: "mat-khau-moi-manh"}); err != nil {
		t.Errorf("sau nhiều lần nhập mật khẩu mới yếu vẫn phải đổi được: %v", err)
	}
}

// Mật khẩu mới trùng mật khẩu hiện tại là lỗi nhập của chính chủ, không phải lần thử mật khẩu: gửi nhiều lần không được
// thành 429 "nhập sai mật khẩu hiện tại" khi chưa sai lần nào.
func TestChangePassword_NewSameAsCurrentDoesNotCount(t *testing.T) {
	f := newStaffFixture(t)
	s := createStaffAccount(t, f.db, "can.bo@dvc.local", nil)
	ctx := context.Background()
	same := dto.ChangePasswordRequest{CurrentPassword: "mat-khau-manh", NewPassword: "mat-khau-manh"}
	for i := 1; i <= auth.LoginMaxFailures+2; i++ {
		_, err := f.staffSvc.ChangePassword(ctx, s, same)
		if appErr := wantAppErr(t, err, 422); appErr.Fields["new_password"] == "" {
			t.Fatalf("lần %d: fields = %v, muốn lỗi ở new_password", i, appErr.Fields)
		}
	}
	if _, err := f.staffSvc.ChangePassword(ctx, s, dto.ChangePasswordRequest{CurrentPassword: "mat-khau-manh", NewPassword: "mat-khau-moi-manh"}); err != nil {
		t.Errorf("sau nhiều lần nhập mật khẩu mới trùng mật khẩu cũ vẫn phải đổi được: %v", err)
	}
}

// Người cầm token bị lộ không dò được mật khẩu hiện tại: sai 5 lần thì lần 6 bị 429 kể cả nhập đúng.
func TestChangePassword_ThrottlesWrongCurrentPassword(t *testing.T) {
	f := newStaffFixture(t)
	s := createStaffAccount(t, f.db, "can.bo@dvc.local", nil)
	ctx := context.Background()
	wrong := dto.ChangePasswordRequest{CurrentPassword: "sai", NewPassword: "mat-khau-moi-manh"}
	for range auth.LoginMaxFailures {
		_, err := f.staffSvc.ChangePassword(ctx, s, wrong)
		wantAppErr(t, err, 422)
	}
	_, err := f.staffSvc.ChangePassword(ctx, s, dto.ChangePasswordRequest{CurrentPassword: "mat-khau-manh", NewPassword: "mat-khau-moi-manh"})
	wantAppErr(t, err, 429)
}

// Hai request đổi mật khẩu song song cùng đọc hash cũ (middleware đọc tài khoản trước): request ghi sau phải bị từ chối
// (401) thay vì ghi đè mật khẩu request kia vừa đặt mà cả hai đều báo thành công.
func TestChangePassword_ConcurrentChangeLosesInsteadOfOverwriting(t *testing.T) {
	f := newStaffFixture(t)
	stale := createStaffAccount(t, f.db, "can.bo@dvc.local", nil) // cả hai request đều cầm bản đọc lúc này
	ctx := context.Background()
	if _, err := f.staffSvc.ChangePassword(ctx, stale, dto.ChangePasswordRequest{CurrentPassword: "mat-khau-manh", NewPassword: "mat-khau-moi-a"}); err != nil {
		t.Fatal(err)
	}
	_, err := f.staffSvc.ChangePassword(ctx, stale, dto.ChangePasswordRequest{CurrentPassword: "mat-khau-manh", NewPassword: "mat-khau-moi-b"})
	wantAppErr(t, err, 401)
	var got models.StaffAccount
	if err := f.db.First(&got, stale.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !auth.CheckPassword(got.PasswordHash, "mat-khau-moi-a") {
		t.Error("mật khẩu của request thắng bị ghi đè")
	}
}
