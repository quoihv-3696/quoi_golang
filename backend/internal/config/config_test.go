package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/config"
)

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
	t.Setenv("DATABASE_URL", "postgres://from-env")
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
	t.Setenv("DATABASE_URL", "postgres://from-env")
	t.Setenv("SUPER_ADMIN_EMAIL", "")
	t.Setenv("SUPER_ADMIN_PASSWORD", "")
	os.Unsetenv("SUPER_ADMIN_EMAIL")
	os.Unsetenv("SUPER_ADMIN_PASSWORD")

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
	t.Setenv("DATABASE_URL", "postgres://from-env")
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
