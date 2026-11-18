package services_test

import (
	"context"
	"errors"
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
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

type fixture struct {
	db       *gorm.DB
	jwt      *auth.JWT
	svc      *services.CitizenAuthService
	sessions *services.RefreshSessionService
	revoker  *services.AccountSessionRevoker
	bl       *auth.RedisBlacklist
	throttle auth.LoginThrottle
	activity *services.ActivityLogService
}

// testIP là IP kết nối giả của các lần đăng nhập trong test service.
const testIP = "203.0.113.10"

func newFixture(t *testing.T) fixture {
	t.Helper()
	db := testutil.DB(t)
	rdb := testutil.Redis(t)
	bl, throttle := auth.NewRedisBlacklist(rdb), testutil.LoginThrottle(t, rdb)
	activity := services.NewActivityLogService(repository.NewActivityLogRepository(db))
	stack := newSessionStack(t, db, bl, activity)
	svc := services.NewCitizenAuthService(repository.NewCitizenRepository(db), stack.sessions, throttle, activity)
	return fixture{db: db, jwt: stack.jwt, svc: svc, sessions: stack.sessions, revoker: stack.revoker, bl: bl, throttle: throttle,
		activity: activity}
}

func validRegister() dto.RegisterCitizenRequest {
	return dto.RegisterCitizenRequest{
		CitizenIDNumber: " 001090000123 ", Password: "mat-khau-manh", FullName: "  Nguyễn Văn An ",
		DateOfBirth: "1990-05-20", Gender: "male", PermanentAddress: "Hà Nội", Phone: " 0912 345 678 ", Email: " An.Nguyen@Example.COM ",
	}
}

// wantAppErr đòi err là *apperr.Error đúng status, trả bản sao để đọc Message / Fields.
func wantAppErr(t *testing.T, err error, status int) apperr.Error {
	t.Helper()
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Status != status {
		t.Fatalf("err = %v, muốn apperr %d", err, status)
	}
	return *appErr
}

// wantStale đòi err là 409 stale_update (khóa lạc quan: dữ liệu đã bị sửa ở nơi khác).
func wantStale(t *testing.T, err error) apperr.Error {
	t.Helper()
	appErr := wantAppErr(t, err, 409)
	if appErr.Code != apperr.CodeStaleUpdate {
		t.Errorf("code = %q; muốn %q", appErr.Code, apperr.CodeStaleUpdate)
	}
	return appErr
}

// wantConflict đòi err là 409 conflict (vi phạm luật nghiệp vụ), khác stale_update để client không xóa chỉnh sửa.
func wantConflict(t *testing.T, err error) apperr.Error {
	t.Helper()
	appErr := wantAppErr(t, err, 409)
	if appErr.Code != apperr.CodeConflict {
		t.Errorf("code = %q; muốn %q", appErr.Code, apperr.CodeConflict)
	}
	return appErr
}

func TestRegister_NormalizesAndHashes(t *testing.T) {
	f := newFixture(t)
	c, err := f.svc.Register(context.Background(), validRegister())
	if err != nil {
		t.Fatal(err)
	}
	if c.CitizenIDNumber != "001090000123" || c.FullName != "Nguyễn Văn An" || c.Email != "an.nguyen@example.com" ||
		c.Phone != "0912345678" {
		t.Errorf("chưa chuẩn hóa: %+v", c)
	}
	if c.PasswordHash == "mat-khau-manh" || !auth.CheckPassword(c.PasswordHash, "mat-khau-manh") {
		t.Error("mật khẩu phải được hash bằng bcrypt")
	}
	if c.MustChangePassword || !c.EmailNotifications || c.Status != models.AccountActive {
		t.Errorf("tự đăng ký: must_change=%v email_notifications=%v status=%s", c.MustChangePassword, c.EmailNotifications, c.Status)
	}
}

func TestRegister_Validation(t *testing.T) {
	f := newFixture(t)
	bad := validRegister()
	bad.CitizenIDNumber = "123456789" // CMND 9 số
	bad.Password = "ngan"
	bad.Email = "khong-phai-email"
	bad.Gender = "unknown"
	bad.DateOfBirth = time.Now().AddDate(1, 0, 0).Format(dto.DateLayout)
	bad.FullName = " "
	bad.Phone = " "
	appErr := wantAppErr(t, func() error { _, err := f.svc.Register(context.Background(), bad); return err }(), 422)
	for _, field := range []string{"citizen_id_number", "password", "email", "gender", "date_of_birth", "full_name", "phone"} {
		if appErr.Fields[field] == "" {
			t.Errorf("thiếu lỗi cho trường %s: %v", field, appErr.Fields)
		}
	}
}

// Mỗi người một CCCD, một email, một SĐT: trùng thì 409 chỉ đúng ô trùng, và không chạy INSERT nào.
func TestRegister_RejectsTakenContactsWithoutWriting(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	first, err := f.svc.Register(ctx, validRegister())
	if err != nil {
		t.Fatal(err)
	}
	// other là người khác hẳn validRegister, edit làm trùng đúng một trường.
	other := func(edit func(*dto.RegisterCitizenRequest)) dto.RegisterCitizenRequest {
		req := validRegister()
		req.CitizenIDNumber, req.Email, req.Phone = "001090000456", "khac@example.com", "0987654321"
		edit(&req)
		return req
	}
	cases := []struct {
		name   string
		req    dto.RegisterCitizenRequest
		fields []string
	}{
		{"trùng cả ba", validRegister(), []string{"citizen_id_number", "email", "phone"}},
		{"trùng CCCD", other(func(r *dto.RegisterCitizenRequest) { r.CitizenIDNumber = "001090000123" }), []string{"citizen_id_number"}},
		{"trùng email khác hoa thường", other(func(r *dto.RegisterCitizenRequest) { r.Email = "AN.NGUYEN@example.com" }), []string{"email"}},
		{"trùng SĐT viết dạng +84", other(func(r *dto.RegisterCitizenRequest) { r.Phone = "+84 912 345 678" }), []string{"phone"}},
		{"trùng SĐT viết dạng +84 thừa số 0", other(func(r *dto.RegisterCitizenRequest) { r.Phone = "+84 0912 345 678" }), []string{"phone"}},
		{"trùng SĐT viết dạng 0084", other(func(r *dto.RegisterCitizenRequest) { r.Phone = "0084 912 345 678" }), []string{"phone"}},
	}
	for _, tc := range cases {
		_, err := f.svc.Register(ctx, tc.req)
		appErr := wantAppErr(t, err, 409)
		if len(appErr.Fields) != len(tc.fields) {
			t.Errorf("%s: fields = %v, muốn đúng %v", tc.name, appErr.Fields, tc.fields)
		}
		for _, field := range tc.fields {
			if appErr.Fields[field] == "" {
				t.Errorf("%s: thiếu lỗi trùng cho %s: %v", tc.name, field, appErr.Fields)
			}
		}
	}

	// INSERT lỗi vẫn tiêu một giá trị sequence: id kế tiếp liền sau chứng tỏ các lần trùng không chạm tới INSERT.
	next, err := f.svc.Register(ctx, other(func(*dto.RegisterCitizenRequest) {}))
	if err != nil {
		t.Fatalf("người không trùng gì vẫn phải đăng ký được: %v", err)
	}
	if next.ID != first.ID+1 {
		t.Errorf("id kế tiếp = %d, muốn %d: lần đăng ký trùng đã chạy INSERT", next.ID, first.ID+1)
	}
}

func TestLogin_CredentialsLockAndLastLogin(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	c, err := f.svc.Register(ctx, validRegister())
	if err != nil {
		t.Fatal(err)
	}

	_, wrongPw := f.svc.Login(ctx, dto.LoginCitizenRequest{CitizenIDNumber: "001090000123", Password: "sai-mat-khau"}, testIP)
	_, unknown := f.svc.Login(ctx, dto.LoginCitizenRequest{CitizenIDNumber: "001090000999", Password: "mat-khau-manh"}, testIP)
	if a, b := wantAppErr(t, wrongPw, 401), wantAppErr(t, unknown, 401); a.Message != b.Message {
		t.Errorf("sai mật khẩu %q và sai CCCD %q phải cùng thông báo", a.Message, b.Message)
	}
	_, err = f.svc.Login(ctx, dto.LoginCitizenRequest{CitizenIDNumber: "", Password: ""}, testIP)
	wantAppErr(t, err, 422)

	res, err := f.svc.Login(ctx, dto.LoginCitizenRequest{CitizenIDNumber: "001090000123", Password: "mat-khau-manh"}, testIP)
	if err != nil {
		t.Fatal(err)
	}
	if res.Token == "" || res.Claims.Type != auth.TokenCitizen || res.Citizen.LastLoginAt == nil {
		t.Errorf("kết quả đăng nhập thiếu token / typ / last_login_at: %+v", res)
	}
	var stored models.Citizen
	if err := f.db.First(&stored, c.ID).Error; err != nil || stored.LastLoginAt == nil {
		t.Errorf("last_login_at chưa lưu DB: %v %v", stored.LastLoginAt, err)
	}

	f.db.Model(&models.Citizen{}).Where("id = ?", c.ID).Update("status", models.AccountLocked)
	_, err = f.svc.Login(ctx, dto.LoginCitizenRequest{CitizenIDNumber: "001090000123", Password: "mat-khau-manh"}, testIP)
	if e := wantAppErr(t, err, 403); e.Code != "account_locked" {
		t.Errorf("code = %s; muốn account_locked", e.Code)
	}
	_, err = f.svc.Login(ctx, dto.LoginCitizenRequest{CitizenIDNumber: "001090000123", Password: "sai-mat-khau"}, testIP)
	wantAppErr(t, err, 401) // sai mật khẩu thì không lộ là tài khoản đang bị khóa
}

func TestLogout_RevokesAccessAndRefreshTokens(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.svc.Register(ctx, validRegister()); err != nil {
		t.Fatal(err)
	}
	res, err := f.svc.Login(ctx, dto.LoginCitizenRequest{CitizenIDNumber: "001090000123", Password: "mat-khau-manh"}, testIP)
	if err != nil {
		t.Fatal(err)
	}
	f.svc.Logout(ctx, res.Token, res.RefreshToken)
	if revoked, err := f.bl.IsRevoked(ctx, res.Claims.ID); err != nil || !revoked {
		t.Errorf("sau đăng xuất jti phải nằm trong blacklist: revoked=%v err=%v", revoked, err)
	}
	_, err = f.svc.Refresh(ctx, res.RefreshToken, nil)
	wantAppErr(t, err, 401)
	var logouts int64
	f.db.Model(&models.ActivityLog{}).Where("action = ? AND actor_id = ?", models.ActionAuthLogout, res.Citizen.ID).Count(&logouts)
	if logouts != 1 {
		t.Errorf("số dòng auth.logout = %d, muốn 1", logouts)
	}
}

// Hai người đăng ký cùng CCCD gần như cùng lúc: cả hai qua bước kiểm trùng, người sau bị unique index chặn ở INSERT.
// Giả lập bằng callback chèn bản ghi của "người kia" (kết nối riêng, đã commit) ngay trước INSERT;
// kết quả vẫn phải là 409 chỉ đúng ô trùng, không phải 500 hay 409 chung chung.
func TestRegister_ConcurrentDuplicateStillNamesFields(t *testing.T) {
	f := newFixture(t)
	sqlDB, err := f.db.DB()
	if err != nil {
		t.Fatal(err)
	}
	raced := false
	err = f.db.Callback().Create().Before("gorm:create").Register("test:concurrent_register", func(*gorm.DB) {
		if raced {
			return
		}
		raced = true
		if _, err := sqlDB.Exec(`INSERT INTO citizens (citizen_id_number, password_hash, must_change_password, full_name,
			date_of_birth, gender, permanent_address, phone, email, email_notifications, status)
			VALUES ('001090000123', 'x', false, 'Người đăng ký trước', '1990-01-01', 'male', 'HN', '0900000001', 'truoc@example.com', true, 'active')`); err != nil {
			t.Errorf("chèn bản ghi của người đăng ký trước: %v", err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = f.svc.Register(context.Background(), validRegister())
	appErr := wantAppErr(t, err, 409)
	if !raced {
		t.Fatal("callback không chạy: test không giả lập được đăng ký cùng lúc")
	}
	if len(appErr.Fields) != 1 || appErr.Fields["citizen_id_number"] == "" {
		t.Errorf("fields = %v, muốn chỉ citizen_id_number", appErr.Fields)
	}
}

// Redis lỗi khi đăng xuất: Logout không có lỗi để trả (handler luôn 204); refresh token vẫn bị thu hồi trong DB và
// auth.logout vẫn được ghi, chỉ jti của access token chưa vào blacklist (access token tự hết hạn).
func TestLogout_BlacklistDownStillRevokesRefreshToken(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.svc.Register(ctx, validRegister()); err != nil {
		t.Fatal(err)
	}
	res, err := f.svc.Login(ctx, dto.LoginCitizenRequest{CitizenIDNumber: "001090000123", Password: "mat-khau-manh"}, testIP)
	if err != nil {
		t.Fatal(err)
	}
	down := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 200 * time.Millisecond, MaxRetries: -1})
	t.Cleanup(func() { _ = down.Close() })
	stack := newSessionStack(t, f.db, auth.NewRedisBlacklist(down), f.activity)
	svc := services.NewCitizenAuthService(repository.NewCitizenRepository(f.db), stack.sessions, f.throttle, f.activity)

	svc.Logout(ctx, res.Token, res.RefreshToken)
	if revoked, err := f.bl.IsRevoked(ctx, res.Claims.ID); err != nil || revoked {
		t.Errorf("Redis lỗi thì jti chưa vào blacklist: revoked = %v, err = %v", revoked, err)
	}
	var active int64
	f.db.Model(&models.RefreshToken{}).Where("account_id = ? AND revoked_at IS NULL", res.Citizen.ID).Count(&active)
	if active != 0 {
		t.Errorf("còn %d refresh token chưa thu hồi sau đăng xuất", active)
	}
	var logouts int64
	f.db.Model(&models.ActivityLog{}).Where("action = ?", models.ActionAuthLogout).Count(&logouts)
	if logouts != 1 {
		t.Errorf("số dòng auth.logout = %d, muốn 1", logouts)
	}
}
