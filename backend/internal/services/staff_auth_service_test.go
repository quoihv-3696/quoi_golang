package services_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

type staffFixture struct {
	fixture
	staffSvc *services.StaffAuthService
}

func newStaffFixture(t *testing.T) staffFixture {
	t.Helper()
	f := newFixture(t)
	svc := services.NewStaffAuthService(repository.NewStaffAccountRepository(f.db), f.sessions, f.throttle, f.activity)
	return staffFixture{fixture: f, staffSvc: svc}
}

// createStaffAccount tạo cán bộ mật khẩu "mat-khau-manh" thuộc một phòng ban.
func createStaffAccount(t *testing.T, db *gorm.DB, email string, mutate func(*models.StaffAccount)) *models.StaffAccount {
	t.Helper()
	hash, err := auth.HashPassword("mat-khau-manh")
	if err != nil {
		t.Fatal(err)
	}
	dept := &models.Department{Code: "D-" + email, Name: "Phòng Tư pháp"}
	if err := db.Create(dept).Error; err != nil {
		t.Fatal(err)
	}
	s := &models.StaffAccount{Email: email, PasswordHash: hash, FullName: "Cán bộ A", Role: models.RoleStaff,
		Status: models.AccountActive, DepartmentID: &dept.ID}
	if mutate != nil {
		mutate(s)
	}
	if err := db.Create(s).Error; err != nil {
		t.Fatal(err)
	}
	return s
}

func TestStaffLogin_SuccessLoadsDepartmentAndLastLogin(t *testing.T) {
	f := newStaffFixture(t)
	s := createStaffAccount(t, f.db, "can.bo@dvc.local", nil)

	res, err := f.staffSvc.Login(context.Background(), dto.LoginStaffRequest{Email: " Can.Bo@DVC.local ", Password: "mat-khau-manh"}, testIP)
	if err != nil {
		t.Fatal(err)
	}
	if res.Staff.ID != s.ID || res.Staff.Department == nil || res.Staff.Department.Name != "Phòng Tư pháp" || res.Staff.LastLoginAt == nil {
		t.Errorf("staff = %+v, department = %+v", res.Staff, res.Staff.Department)
	}
	if res.Claims.Type != auth.TokenStaff || res.Claims.ExpiresAt.Sub(res.Claims.IssuedAt.Time) != auth.DefaultAccessTTL {
		t.Errorf("claims = %+v; muốn typ=staff, hạn 7 ngày", res.Claims)
	}
}

func TestStaffLogin_ErrorsDoNotRevealAccounts(t *testing.T) {
	f := newStaffFixture(t)
	ctx := context.Background()
	createStaffAccount(t, f.db, "can.bo@dvc.local", nil)
	createStaffAccount(t, f.db, "bi.khoa@dvc.local", func(s *models.StaffAccount) { s.Status = models.AccountLocked })

	_, wrongPw := f.staffSvc.Login(ctx, dto.LoginStaffRequest{Email: "can.bo@dvc.local", Password: "sai-mat-khau"}, testIP)
	_, unknown := f.staffSvc.Login(ctx, dto.LoginStaffRequest{Email: "khong.co@dvc.local", Password: "mat-khau-manh"}, testIP)
	if a, b := wantAppErr(t, wrongPw, 401), wantAppErr(t, unknown, 401); a.Message != b.Message {
		t.Errorf("sai mật khẩu %q và sai email %q phải cùng thông báo", a.Message, b.Message)
	}
	_, lockedWrong := f.staffSvc.Login(ctx, dto.LoginStaffRequest{Email: "bi.khoa@dvc.local", Password: "sai-mat-khau"}, testIP)
	wantAppErr(t, lockedWrong, 401) // sai mật khẩu thì không được biết tài khoản bị khóa
	_, lockedRight := f.staffSvc.Login(ctx, dto.LoginStaffRequest{Email: "bi.khoa@dvc.local", Password: "mat-khau-manh"}, testIP)
	if e := wantAppErr(t, lockedRight, 403); e.Code != "account_locked" {
		t.Errorf("code = %s; muốn account_locked", e.Code)
	}
	_, empty := f.staffSvc.Login(ctx, dto.LoginStaffRequest{}, testIP)
	wantAppErr(t, empty, 422)
}

// Sai 5 lần (kể cả email không tồn tại) thì lần 6 bị 429 dù đúng mật khẩu; đăng nhập đúng trước đó thì đếm lại từ đầu.
func TestStaffLogin_ThrottlesAfterFiveFailures(t *testing.T) {
	f := newStaffFixture(t)
	ctx := context.Background()
	createStaffAccount(t, f.db, "can.bo@dvc.local", nil)
	wrong := dto.LoginStaffRequest{Email: "can.bo@dvc.local", Password: "sai-mat-khau"}
	right := dto.LoginStaffRequest{Email: "can.bo@dvc.local", Password: "mat-khau-manh"}

	for range auth.LoginMaxFailures - 1 {
		_, err := f.staffSvc.Login(ctx, wrong, testIP)
		wantAppErr(t, err, 401)
	}
	if _, err := f.staffSvc.Login(ctx, right, testIP); err != nil {
		t.Fatalf("đúng mật khẩu khi chưa đủ 5 lần sai: %v", err)
	}
	for range auth.LoginMaxFailures {
		_, err := f.staffSvc.Login(ctx, wrong, testIP)
		wantAppErr(t, err, 401) // đã đếm lại từ 0 sau lần đúng
	}
	_, err := f.staffSvc.Login(ctx, right, testIP)
	if appErr := wantAppErr(t, err, 429); appErr.RetryAfter <= 14*time.Minute {
		t.Errorf("RetryAfter = %v, muốn ~15 phút", appErr.RetryAfter)
	}
	if _, err := f.staffSvc.Login(ctx, right, "203.0.113.99"); err != nil {
		t.Errorf("IP khác đếm riêng nên vẫn đăng nhập được: %v", err)
	}

	unknown := dto.LoginStaffRequest{Email: "khong.co@dvc.local", Password: "x"}
	for range auth.LoginMaxFailures {
		_, _ = f.staffSvc.Login(ctx, unknown, testIP)
	}
	_, err = f.staffSvc.Login(ctx, unknown, testIP)
	wantAppErr(t, err, 429)
}

func TestStaffLogin_ThrottleStoreDownReturns503(t *testing.T) {
	f := newStaffFixture(t)
	createStaffAccount(t, f.db, "can.bo@dvc.local", nil)
	down := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 200 * time.Millisecond, MaxRetries: -1})
	t.Cleanup(func() { _ = down.Close() })
	svc := services.NewStaffAuthService(repository.NewStaffAccountRepository(f.db), f.sessions, auth.NewRedisLoginThrottle(down), f.activity)

	_, err := svc.Login(context.Background(), dto.LoginStaffRequest{Email: "can.bo@dvc.local", Password: "mat-khau-manh"}, testIP)
	wantAppErr(t, err, 503)
	if !strings.Contains(err.Error(), "127.0.0.1:1") {
		t.Errorf("lỗi phải giữ nguyên nhân gốc (địa chỉ Redis) để ghi log, được %q", err)
	}
}

// Ghi lần thử trước khi so mật khẩu: 12 lần đăng nhập sai gửi cùng lúc chỉ có 5 lần được so (401), còn lại 429.
func TestStaffLogin_ConcurrentWrongPasswordsCheckedAtMostFiveTimes(t *testing.T) {
	f := newStaffFixture(t)
	createStaffAccount(t, f.db, "can.bo@dvc.local", nil)
	var unauthorized, tooMany atomic.Int32
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			_, err := f.staffSvc.Login(context.Background(), dto.LoginStaffRequest{Email: "can.bo@dvc.local", Password: "sai"}, testIP)
			var appErr *apperr.Error
			if errors.As(err, &appErr) {
				switch appErr.Status {
				case 401:
					unauthorized.Add(1)
				case 429:
					tooMany.Add(1)
				}
			}
		})
	}
	wg.Wait()
	if unauthorized.Load() != auth.LoginMaxFailures || tooMany.Load() != 12-auth.LoginMaxFailures {
		t.Errorf("401 = %d, 429 = %d; muốn đúng %d lần so mật khẩu", unauthorized.Load(), tooMany.Load(), auth.LoginMaxFailures)
	}
}

func TestStaffLogin_RejectsOverlongEmail(t *testing.T) {
	f := newStaffFixture(t)
	_, err := f.staffSvc.Login(context.Background(), dto.LoginStaffRequest{Email: strings.Repeat("a", 255) + "@x.vn", Password: "x"}, testIP)
	wantAppErr(t, err, 422)
}
