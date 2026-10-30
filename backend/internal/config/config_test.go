package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/config"
)

// setRequiredEnv đặt các biến bắt buộc để test tập trung vào phần cấu hình đang kiểm.
func setRequiredEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://from-env")
	t.Setenv("JWT_SECRET", testJWTSecret)
	t.Setenv("REDIS_URL", "redis://from-env:6379/0")
}

const testJWTSecret = "test-secret-at-least-32-characters-long"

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
	for _, k := range []string{"PORT", "SMTP_ADDR", "MAIL_FROM", "STORAGE_DIR", "MAX_UPLOAD_MB", "COOKIE_SECURE", "ADMIN_COOKIE_SECURE", "SEED_DEMO", "TRUSTED_PROXIES"} {
		t.Setenv(k, "")
	}
	cfg, err := config.Load(missing)
	if err != nil {
		t.Fatal(err)
	}
	// Quên đặt COOKIE_SECURE khi deploy thì cookie vẫn chỉ gửi qua HTTPS; không đặt proxy tin cậy thì dùng IP kết nối.
	if cfg.Port != "8080" || cfg.SMTPAddr != "localhost:1025" || cfg.StorageDir != "./storage" || cfg.MaxUploadMB != 10 ||
		cfg.JWTSecret != testJWTSecret || !cfg.CookieSecure || len(cfg.TrustedProxies) != 0 ||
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

// Không có khóa JWT mặc định: thiếu hoặc quá ngắn thì app dừng, không chạy bằng khóa ai cũng biết.
func TestLoad_RequiresLongJWTSecret(t *testing.T) {
	setRequiredEnv(t)
	missing := filepath.Join(t.TempDir(), "missing.env")
	for _, bad := range []string{"", "ngan-qua", strings.Repeat("k", 31), strings.Repeat(" ", 40)} {
		t.Setenv("JWT_SECRET", bad)
		if _, err := config.Load(missing); err == nil || !strings.Contains(err.Error(), "JWT_SECRET") {
			t.Errorf("JWT_SECRET=%q: err = %v, muốn lỗi nêu JWT_SECRET", bad, err)
		}
	}
	t.Setenv("JWT_SECRET", strings.Repeat("k", 32))
	if cfg, err := config.Load(missing); err != nil || cfg.JWTSecret != strings.Repeat("k", 32) {
		t.Errorf("khóa đủ 32 ký tự phải được nhận: %v", err)
	}
}
