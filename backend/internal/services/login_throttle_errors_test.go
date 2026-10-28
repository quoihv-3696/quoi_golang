package services_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// failingThrottle giả kho đếm lỗi đúng ở một bước, để kiểm mọi nhánh lỗi Redis của đăng nhập đều thành 503.
type failingThrottle struct{ failOn string }

var errStoreDown = errors.New("redis: connection refused")

func (f failingThrottle) Attempt(context.Context, string) (time.Duration, error) {
	if f.failOn == "attempt" {
		return 0, errStoreDown
	}
	return 0, nil
}

func (f failingThrottle) Reset(context.Context, string) error {
	if f.failOn == "reset" {
		return errStoreDown
	}
	return nil
}

// Không ghi được lần thử thì không kiểm mật khẩu (kẻ đoán mật khẩu sẽ không bao giờ bị chặn);
// không xóa được bộ đếm thì không cấp token.
func TestLogin_ThrottleStoreErrorsReturn503(t *testing.T) {
	f := newStaffFixture(t)
	createStaffAccount(t, f.db, "can.bo@dvc.local", nil)
	cases := []struct {
		name, failOn, password string
	}{
		{"ghi lần thử lỗi (đúng mật khẩu)", "attempt", "mat-khau-manh"},
		{"ghi lần thử lỗi (sai mật khẩu)", "attempt", "sai-mat-khau"},
		{"xóa bộ đếm sau khi đúng lỗi", "reset", "mat-khau-manh"},
	}
	for _, tc := range cases {
		svc := services.NewStaffAuthService(repository.NewStaffAccountRepository(f.db), f.jwt, f.bl, failingThrottle{failOn: tc.failOn}, f.activity)
		res, err := svc.Login(context.Background(), dto.LoginStaffRequest{Email: "can.bo@dvc.local", Password: tc.password}, testIP)
		if res != nil {
			t.Errorf("%s: không được cấp token", tc.name)
		}
		wantAppErr(t, err, 503)
		// Giữ nguyên chuỗi lỗi (%w), không chỉ chép chữ: tầng trên còn errors.Is được (vd. context.Canceled khi client ngắt).
		if !errors.Is(err, errStoreDown) {
			t.Errorf("%s: lỗi phải bọc nguyên nhân gốc (errors.Is), được %v", tc.name, err)
		}
	}
	// Không kiểm được giới hạn thì chưa kiểm mật khẩu (attempt) hoặc chưa đăng nhập xong (reset): không ghi log nào.
	var n int64
	f.db.Model(&models.ActivityLog{}).Where("action IN ?", []string{models.ActionAuthLogin, models.ActionAuthLoginFailed}).Count(&n)
	if n != 0 {
		t.Errorf("đăng nhập lỗi 503 vẫn ghi %d dòng log", n)
	}
}
