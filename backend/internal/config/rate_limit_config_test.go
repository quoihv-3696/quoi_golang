package config_test

import (
	"bytes"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/config"
	"github.com/awesome-academy/quoi_golang/backend/internal/ratelimit"
)

// Sau Next mọi request đến từ IP của Next: triển khai thật (COOKIE_SECURE=true, kể cả không đặt) mà quên TRUSTED_PROXIES
// thì rate limit theo IP gộp mọi người làm một → dừng lúc khởi động. Dev (COOKIE_SECURE=false) chỉ cảnh báo.
func TestLoad_TrustedProxiesRequiredWhenCookieSecure(t *testing.T) {
	setRequiredEnv(t)
	missing := filepath.Join(t.TempDir(), "missing.env")
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	t.Setenv("TRUSTED_PROXIES", "")
	t.Setenv("ADMIN_COOKIE_SECURE", "")
	for _, secure := range []string{"", "true"} {
		t.Setenv("COOKIE_SECURE", secure)
		if _, err := config.Load(missing); err == nil || !strings.Contains(err.Error(), "TRUSTED_PROXIES") {
			t.Errorf("COOKIE_SECURE=%q, TRUSTED_PROXIES trống: err = %v; muốn lỗi nêu TRUSTED_PROXIES", secure, err)
		}
	}

	t.Setenv("COOKIE_SECURE", "false")
	cfg, err := config.Load(missing)
	if err != nil || len(cfg.TrustedProxies) != 0 {
		t.Fatalf("dev: TrustedProxies = %v, err = %v; muốn chạy được với IP kết nối trực tiếp", cfg.TrustedProxies, err)
	}
	if out := logs.String(); !strings.Contains(out, "level=WARN") || !strings.Contains(out, "TRUSTED_PROXIES") {
		t.Errorf("log = %q, muốn cảnh báo TRUSTED_PROXIES trống", out)
	}

	logs.Reset()
	t.Setenv("COOKIE_SECURE", "true")
	t.Setenv("TRUSTED_PROXIES", "10.0.0.5")
	if _, err := config.Load(missing); err != nil || strings.Contains(logs.String(), "TRUSTED_PROXIES") {
		t.Errorf("có TRUSTED_PROXIES: err = %v, log = %q; muốn chạy, không cảnh báo", err, logs.String())
	}
}

// relaxed (×100) cùng COOKIE_SECURE=true thường là chép nhầm .env.example lên môi trường thật: cảnh báo, không chặn.
func TestLoad_RelaxedProfileWarnsWhenCookieSecure(t *testing.T) {
	setRequiredEnv(t)
	missing := filepath.Join(t.TempDir(), "missing.env")
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	t.Setenv("RATE_LIMIT_PROFILE", "relaxed")
	t.Setenv("ADMIN_COOKIE_SECURE", "")
	for _, tc := range []struct {
		secure   string
		wantWarn bool
	}{{"true", true}, {"false", false}} {
		logs.Reset()
		t.Setenv("COOKIE_SECURE", tc.secure)
		cfg, err := config.Load(missing)
		warned := strings.Contains(logs.String(), "RATE_LIMIT_PROFILE=relaxed")
		if err != nil || cfg.RateLimitProfile != ratelimit.ProfileRelaxed || warned != tc.wantWarn {
			t.Errorf("COOKIE_SECURE=%s: profile %q, err %v, cảnh báo %v; muốn relaxed, cảnh báo %v", tc.secure,
				cfg.RateLimitProfile, err, warned, tc.wantWarn)
		}
	}
}

func TestLoad_RateLimitProfile(t *testing.T) {
	setRequiredEnv(t)
	missing := filepath.Join(t.TempDir(), "missing.env")
	for in, want := range map[string]ratelimit.Profile{"": ratelimit.ProfileStandard, "standard": ratelimit.ProfileStandard,
		" relaxed ": ratelimit.ProfileRelaxed} {
		t.Setenv("RATE_LIMIT_PROFILE", in)
		cfg, err := config.Load(missing)
		if err != nil || cfg.RateLimitProfile != want {
			t.Errorf("RATE_LIMIT_PROFILE=%q: profile = %q, err = %v; muốn %q", in, cfg.RateLimitProfile, err, want)
		}
	}
	for _, bad := range []string{"loose", "Relaxed", "off"} {
		t.Setenv("RATE_LIMIT_PROFILE", bad)
		if _, err := config.Load(missing); err == nil || !strings.Contains(err.Error(), "RATE_LIMIT_PROFILE") {
			t.Errorf("RATE_LIMIT_PROFILE=%q: err = %v; muốn lỗi nêu tên biến", bad, err)
		}
	}
}
