package config_test

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/config"
	"github.com/awesome-academy/quoi_golang/backend/internal/ratelimit"
)

// setRequiredEnv đặt các biến bắt buộc để test tập trung vào phần cấu hình đang kiểm.
func setRequiredEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://from-env")
	t.Setenv("JWT_PRIVATE_KEY", testJWTPrivateKey)
	t.Setenv("JWT_SECRET", "")
	t.Setenv("REDIS_URL", "redis://from-env:6379/0")
	t.Setenv("RABBITMQ_URL", "amqp://psms:psms@localhost:5673/")
	// COOKIE_SECURE mặc định true đòi TRUSTED_PROXIES; test kiểm riêng trường hợp trống tự đặt lại.
	t.Setenv("TRUSTED_PROXIES", "10.0.0.5")
	t.Setenv("RATE_LIMIT_PROFILE", "")
}

// testJWTPrivateKey là base64 của seed 32 byte toàn số 7: chỉ để test, không dùng được ở đâu khác.
var testJWTPrivateKey = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))

// Quên đặt DATABASE_URL khi deploy phải dừng ngay, không được tự kết nối tới DB localhost mặc định.
func TestLoad_RequiresDatabaseURL(t *testing.T) {
	for _, blank := range []string{"", "   "} {
		t.Setenv("DATABASE_URL", blank)
		_, err := config.Load(filepath.Join(t.TempDir(), "missing.env"))
		if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
			t.Fatalf("DATABASE_URL=%q: err = %v, muốn lỗi nêu thiếu DATABASE_URL", blank, err)
		}
	}
}

func TestLoad_MissingEnvFileIsNotAnError(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("SUPER_ADMIN_EMAIL", "")
	cfg, err := config.Load(filepath.Join(t.TempDir(), "missing.env"))
	if err != nil {
		t.Fatalf("thiếu file .env không phải lỗi khi biến đã có trong môi trường: %v", err)
	}
	if cfg.DatabaseURL != "postgres://from-env" || cfg.SuperAdminEmail != "" {
		t.Errorf("cfg = %+v, muốn DATABASE_URL từ môi trường và super admin trống", cfg)
	}
}

func TestLoad_EnvironmentOverridesFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".env")
	content := "DATABASE_URL=postgres://from-file\nSUPER_ADMIN_EMAIL=file@dvc.local\nSUPER_ADMIN_PASSWORD=from-file\n"
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	setRequiredEnv(t)
	t.Setenv("SUPER_ADMIN_EMAIL", "")
	t.Setenv("SUPER_ADMIN_PASSWORD", "")
	// t.Setenv khôi phục giá trị cũ sau test; Unsetenv để godotenv coi như biến chưa đặt và đọc từ file.
	for _, k := range []string{"SUPER_ADMIN_EMAIL", "SUPER_ADMIN_PASSWORD"} {
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}

	cfg, err := config.Load(file)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DatabaseURL != "postgres://from-env" {
		t.Errorf("DatabaseURL = %q, muốn giá trị từ biến môi trường", cfg.DatabaseURL)
	}
	if cfg.SuperAdminEmail != "file@dvc.local" || cfg.SuperAdminPassword != "from-file" {
		t.Errorf("super admin = %q/%q, muốn đọc từ file khi môi trường chưa đặt", cfg.SuperAdminEmail, cfg.SuperAdminPassword)
	}
}

func TestLoad_ReturnsErrorWhenEnvPathIsUnreadable(t *testing.T) {
	dir := t.TempDir() // tồn tại nhưng là thư mục, không đọc như file được
	_, err := config.Load(dir)
	if err == nil || !strings.Contains(err.Error(), "đọc "+dir) {
		t.Fatalf("err = %v, muốn lỗi đọc file cấu hình", err)
	}
}

func TestLoad_SeedDemo(t *testing.T) {
	setRequiredEnv(t)
	missing := filepath.Join(t.TempDir(), "missing.env")
	for _, tc := range []struct {
		value   string
		want    bool
		wantErr bool
	}{{"", false, false}, {"true", true, false}, {"1", true, false}, {"false", false, false}, {"maybe", false, true}} {
		t.Setenv("SEED_DEMO", tc.value)
		cfg, err := config.Load(missing)
		if (err != nil) != tc.wantErr || cfg.SeedDemo != tc.want {
			t.Errorf("SEED_DEMO=%q: SeedDemo = %v, err = %v; muốn %v, lỗi = %v", tc.value, cfg.SeedDemo, err, tc.want, tc.wantErr)
		}
	}
}

func TestLoad_SecretsAndOptionalServices(t *testing.T) {
	setRequiredEnv(t)
	missing := filepath.Join(t.TempDir(), "missing.env")
	t.Setenv("REDIS_URL", "redis://redis:6379/0")
	t.Setenv("DEFAULT_USER_PASSWORD", "Mat-khau-tam-123")
	t.Setenv("SUPER_ADMIN_EMAIL", "admin@dvc.local")
	t.Setenv("SUPER_ADMIN_PASSWORD", "Admin-secret-456")
	cfg, err := config.Load(missing)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RedisURL != "redis://redis:6379/0" || cfg.DefaultUserPassword != "Mat-khau-tam-123" ||
		cfg.SuperAdminEmail != "admin@dvc.local" || cfg.SuperAdminPassword != "Admin-secret-456" {
		t.Errorf("không đọc đúng biến môi trường: redis=%q default=%q admin=%q", cfg.RedisURL, cfg.DefaultUserPassword, cfg.SuperAdminEmail)
	}

	t.Setenv("DEFAULT_USER_PASSWORD", "")
	if cfg, err = config.Load(missing); err != nil || cfg.DefaultUserPassword != "" {
		t.Errorf("biến trống phải cho giá trị rỗng (không có mặc định ngầm): default=%q err=%v", cfg.DefaultUserPassword, err)
	}
}

// Thiếu Redis thì token đã đăng xuất vẫn dùng được: phải dừng ngay khi khởi động.
func TestLoad_RequiresRedisURL(t *testing.T) {
	setRequiredEnv(t)
	for _, blank := range []string{"", "   "} {
		t.Setenv("REDIS_URL", blank)
		if _, err := config.Load(filepath.Join(t.TempDir(), "missing.env")); err == nil || !strings.Contains(err.Error(), "REDIS_URL") {
			t.Errorf("REDIS_URL=%q: err = %v, muốn lỗi nêu thiếu REDIS_URL", blank, err)
		}
	}
}

func TestLoad_ServerSettings(t *testing.T) {
	setRequiredEnv(t)
	missing := filepath.Join(t.TempDir(), "missing.env")
	for _, k := range []string{"PORT", "SMTP_ADDR", "MAIL_FROM", "STORAGE_DIR", "MAX_UPLOAD_MB", "COOKIE_SECURE", "ADMIN_COOKIE_SECURE", "SEED_DEMO"} {
		t.Setenv(k, "")
	}
	cfg, err := config.Load(missing)
	if err != nil {
		t.Fatal(err)
	}
	// Quên đặt COOKIE_SECURE khi deploy thì cookie vẫn chỉ gửi qua HTTPS; rate limit mặc định profile standard.
	if cfg.Port != "8080" || cfg.SMTPAddr != "localhost:1025" || cfg.StorageDir != "./storage" || cfg.MaxUploadMB != 10 ||
		!cfg.CookieSecure || cfg.RateLimitProfile != ratelimit.ProfileStandard ||
		!strings.Contains(cfg.MailFrom, "no-reply@dvc.local") {
		t.Errorf("mặc định sai: %+v", cfg)
	}
	if cfg.MaxUploadBytes() != 10<<20 {
		t.Errorf("MaxUploadBytes = %d, muốn 10MB", cfg.MaxUploadBytes())
	}

	t.Setenv("MAX_UPLOAD_MB", "25")
	t.Setenv("COOKIE_SECURE", "false") // chạy local bằng http
	if cfg, err = config.Load(missing); err != nil || cfg.MaxUploadMB != 25 || cfg.CookieSecure {
		t.Errorf("MaxUploadMB = %d, CookieSecure = %v, err = %v; muốn 25, false", cfg.MaxUploadMB, cfg.CookieSecure, err)
	}
	for _, bad := range []string{"0", "-3", "mười", "101", "99999999999999999999"} {
		t.Setenv("MAX_UPLOAD_MB", bad)
		if _, err := config.Load(missing); err == nil || !strings.Contains(err.Error(), "MAX_UPLOAD_MB") {
			t.Errorf("MAX_UPLOAD_MB=%q: err = %v, muốn lỗi nêu tên biến", bad, err)
		}
	}
	t.Setenv("MAX_UPLOAD_MB", "")
	t.Setenv("COOKIE_SECURE", "có")
	if _, err := config.Load(missing); err == nil {
		t.Error("COOKIE_SECURE không phải bool phải báo lỗi")
	}
}

// COOKIE_SECURE thay ADMIN_COOKIE_SECURE (phase 09, áp cả cookie công dân); file .env cũ chỉ có tên cũ vẫn dùng được,
// có cả hai thì tên mới thắng.
func TestLoad_CookieSecureFallsBackToOldName(t *testing.T) {
	setRequiredEnv(t)
	missing := filepath.Join(t.TempDir(), "missing.env")
	cases := []struct {
		name, newValue, oldValue string
		want                     bool
	}{
		{"chỉ tên cũ = false", "", "false", false},
		{"chỉ tên mới = false", "false", "", false},
		{"tên mới thắng tên cũ", "true", "false", true},
		{"không đặt gì", "", "", true},
	}
	for _, tc := range cases {
		t.Setenv("COOKIE_SECURE", tc.newValue)
		t.Setenv("ADMIN_COOKIE_SECURE", tc.oldValue)
		cfg, err := config.Load(missing)
		if err != nil || cfg.CookieSecure != tc.want {
			t.Errorf("%s: CookieSecure = %v, err = %v; muốn %v", tc.name, cfg.CookieSecure, err, tc.want)
		}
	}
}

// TRUSTED_PROXIES nhận CIDR hoặc IP đơn lẻ (hiểu là một địa chỉ); giá trị sai thì app dừng, không âm thầm bỏ qua.
func TestLoad_TrustedProxies(t *testing.T) {
	setRequiredEnv(t)
	missing := filepath.Join(t.TempDir(), "missing.env")
	t.Setenv("TRUSTED_PROXIES", " 10.0.0.0/8, 172.18.0.5 ,, 2001:db8::1 ")
	cfg, err := config.Load(missing)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"10.0.0.0/8", "172.18.0.5/32", "2001:db8::1/128"}
	if len(cfg.TrustedProxies) != len(want) {
		t.Fatalf("TrustedProxies = %v, muốn %v", cfg.TrustedProxies, want)
	}
	for i, ipNet := range cfg.TrustedProxies {
		if ipNet.String() != want[i] {
			t.Errorf("TrustedProxies[%d] = %s, muốn %s", i, ipNet, want[i])
		}
	}
	for _, bad := range []string{"10.0.0.0/33", "next-server", "10.0.0.1/8x"} {
		t.Setenv("TRUSTED_PROXIES", bad)
		if _, err := config.Load(missing); err == nil || !strings.Contains(err.Error(), "TRUSTED_PROXIES") {
			t.Errorf("TRUSTED_PROXIES=%q: err = %v, muốn lỗi nêu tên biến", bad, err)
		}
	}
}

// Không có khóa JWT mặc định: thiếu hoặc sai thì app dừng, không chạy bằng khóa ai cũng biết.
func TestLoad_RequiresValidJWTPrivateKey(t *testing.T) {
	setRequiredEnv(t)
	missing := filepath.Join(t.TempDir(), "missing.env")
	short := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 31))
	for _, bad := range []string{"", "   ", "khong-phai-base64!", short} {
		t.Setenv("JWT_PRIVATE_KEY", bad)
		_, err := config.Load(missing)
		if err == nil || !strings.Contains(err.Error(), "JWT_PRIVATE_KEY") || !strings.Contains(err.Error(), "make keygen") {
			t.Errorf("JWT_PRIVATE_KEY=%q: err = %v, muốn lỗi nêu JWT_PRIVATE_KEY và cách tạo khóa", bad, err)
		}
		if bad != "" && strings.TrimSpace(bad) != "" && strings.Contains(err.Error(), bad) {
			t.Errorf("lỗi không được chứa giá trị khóa")
		}
	}
	t.Setenv("JWT_PRIVATE_KEY", testJWTPrivateKey)
	cfg, err := config.Load(missing)
	if err != nil || len(cfg.JWTPrivateKey) != ed25519.PrivateKeySize {
		t.Fatalf("khóa hợp lệ phải được nhận: %v", err)
	}
}

// JWT_SECRET (HS256 cũ) bị bỏ qua nhưng có cảnh báo, và không thay được JWT_PRIVATE_KEY.
func TestLoad_JWTSecretIsIgnoredWithWarning(t *testing.T) {
	setRequiredEnv(t)
	missing := filepath.Join(t.TempDir(), "missing.env")
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	t.Setenv("JWT_SECRET", "test-secret-at-least-32-characters-long")
	if _, err := config.Load(missing); err != nil {
		t.Fatal(err)
	}
	if out := logs.String(); !strings.Contains(out, "JWT_SECRET") || !strings.Contains(out, "bỏ qua") || strings.Contains(out, "test-secret") {
		t.Errorf("log = %q, muốn cảnh báo JWT_SECRET bị bỏ qua (không in giá trị)", out)
	}

	t.Setenv("JWT_PRIVATE_KEY", "")
	if _, err := config.Load(missing); err == nil {
		t.Error("chỉ có JWT_SECRET mà thiếu JWT_PRIVATE_KEY phải bị từ chối")
	}
}

func TestLoad_SessionSettings(t *testing.T) {
	setRequiredEnv(t)
	missing := filepath.Join(t.TempDir(), "missing.env")
	for _, k := range []string{"ACCESS_TOKEN_TTL", "REFRESH_TOKEN_TTL", "REFRESH_FAMILY_MAX_AGE", "APP_ALLOWED_ORIGINS"} {
		t.Setenv(k, "")
	}
	cfg, err := config.Load(missing)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AccessTokenTTL != 15*time.Minute || cfg.RefreshTokenTTL != 168*time.Hour || cfg.RefreshFamilyMaxAge != 720*time.Hour ||
		!slices.Equal(cfg.AllowedOrigins, []string{"http://localhost:3000"}) {
		t.Errorf("mặc định sai: %v %v %v %v", cfg.AccessTokenTTL, cfg.RefreshTokenTTL, cfg.RefreshFamilyMaxAge, cfg.AllowedOrigins)
	}

	t.Setenv("ACCESS_TOKEN_TTL", "30m")
	t.Setenv("REFRESH_TOKEN_TTL", "24h")
	t.Setenv("REFRESH_FAMILY_MAX_AGE", "48h")
	t.Setenv("APP_ALLOWED_ORIGINS", " https://DVC.example.gov.vn/ , http://localhost:3000 ")
	cfg, err = config.Load(missing)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AccessTokenTTL != 30*time.Minute || cfg.RefreshTokenTTL != 24*time.Hour || cfg.RefreshFamilyMaxAge != 48*time.Hour ||
		!slices.Equal(cfg.AllowedOrigins, []string{"https://dvc.example.gov.vn", "http://localhost:3000"}) {
		t.Errorf("giá trị đặt sai: %v %v %v %v", cfg.AccessTokenTTL, cfg.RefreshTokenTTL, cfg.RefreshFamilyMaxAge, cfg.AllowedOrigins)
	}
}

func TestLoad_RejectsBadSessionSettings(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.env")
	cases := []struct{ key, value string }{
		{"ACCESS_TOKEN_TTL", "abc"}, {"ACCESS_TOKEN_TTL", "0s"}, {"REFRESH_TOKEN_TTL", "-1h"}, {"REFRESH_FAMILY_MAX_AGE", "30"},
		{"APP_ALLOWED_ORIGINS", "localhost:3000"}, {"APP_ALLOWED_ORIGINS", "https://a.example/path"},
		{"APP_ALLOWED_ORIGINS", "ftp://a.example"}, {"APP_ALLOWED_ORIGINS", ","},
		{"APP_ALLOWED_ORIGINS", "*"}, {"APP_ALLOWED_ORIGINS", "https://a.example?x=1"}, {"APP_ALLOWED_ORIGINS", "https://a.example#f"},
		{"APP_ALLOWED_ORIGINS", "https://user@a.example"},
	}
	for _, tc := range cases {
		t.Run(tc.key+"="+tc.value, func(t *testing.T) {
			setRequiredEnv(t)
			t.Setenv(tc.key, tc.value)
			if _, err := config.Load(missing); err == nil || !strings.Contains(err.Error(), tc.key) {
				t.Errorf("%s=%q: err = %v, muốn lỗi nêu tên biến", tc.key, tc.value, err)
			}
		})
	}
}
