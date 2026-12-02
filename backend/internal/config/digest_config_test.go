package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/config"
)

func TestLoad_DigestDefaults(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("DIGEST_CRON", "")
	t.Setenv("DIGEST_STALE_DAYS", "")
	cfg, err := config.Load(filepath.Join(t.TempDir(), "missing.env"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DigestCron != "*/5 7-9 * * *" || cfg.DigestStaleDays != 3 {
		t.Errorf("DigestCron = %q, DigestStaleDays = %d; muốn mặc định */5 7-9 * * * và 3", cfg.DigestCron, cfg.DigestStaleDays)
	}
}

func TestLoad_DigestInvalidValuesStopBoot(t *testing.T) {
	setRequiredEnv(t)
	missing := filepath.Join(t.TempDir(), "missing.env")
	cases := []struct{ key, value string }{
		{"DIGEST_CRON", "not a cron"},
		{"DIGEST_CRON", "*/5 7-9 * *"},
		{"DIGEST_STALE_DAYS", "0"},
		{"DIGEST_STALE_DAYS", "61"},
		{"DIGEST_STALE_DAYS", "abc"},
	}
	for _, c := range cases {
		t.Setenv("DIGEST_CRON", "")
		t.Setenv("DIGEST_STALE_DAYS", "")
		t.Setenv(c.key, c.value)
		if _, err := config.Load(missing); err == nil || !strings.Contains(err.Error(), c.key) {
			t.Errorf("%s=%q: err = %v; muốn lỗi nêu %s", c.key, c.value, err, c.key)
		}
	}
}

func TestLoad_DigestValidValues(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("DIGEST_CRON", "* * * * *")
	t.Setenv("DIGEST_STALE_DAYS", "60")
	cfg, err := config.Load(filepath.Join(t.TempDir(), "missing.env"))
	if err != nil || cfg.DigestCron != "* * * * *" || cfg.DigestStaleDays != 60 {
		t.Fatalf("cfg = %q/%d, err = %v", cfg.DigestCron, cfg.DigestStaleDays, err)
	}
}

// .env.example phải nạp được: DIGEST_CRON có dấu cách nên đã đặt trong ngoặc kép.
func TestLoad_EnvExampleDigestParses(t *testing.T) {
	setRequiredEnv(t)
	raw, err := os.ReadFile("../../.env.example")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(file, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	// Bỏ hẳn biến khỏi môi trường để Load đọc giá trị từ file (t.Setenv khôi phục khi test xong).
	for _, k := range []string{"DIGEST_CRON", "DIGEST_STALE_DAYS"} {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := config.Load(file)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DigestCron != "*/5 7-9 * * *" || cfg.DigestStaleDays != 3 {
		t.Errorf("DigestCron = %q, DigestStaleDays = %d", cfg.DigestCron, cfg.DigestStaleDays)
	}
}
