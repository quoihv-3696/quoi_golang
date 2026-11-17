package config_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/config"
)

// Trình duyệt gửi "Origin: https://x" (không kèm cổng mặc định) nên origin cấu hình phải được chuẩn hóa về đúng dạng đó,
// nếu không guard CSRF chặn nhầm mọi request hợp lệ.
func TestLoad_AllowedOriginsNormalizesDefaultPortsAndCase(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.env")
	cases := []struct {
		raw  string
		want []string
	}{
		{"https://X.example:443", []string{"https://x.example"}},
		{"http://x.example:80/", []string{"http://x.example"}},
		{"https://x.example:8443, http://x.example:443", []string{"https://x.example:8443", "http://x.example:443"}},
		{"HTTPS://Dvc.Example.gov.vn", []string{"https://dvc.example.gov.vn"}},
		{"http://[::1]:80, http://[::1]:3000", []string{"http://[::1]", "http://[::1]:3000"}},
	}
	for _, tc := range cases {
		t.Run(tc.raw, func(t *testing.T) {
			setRequiredEnv(t)
			t.Setenv("APP_ALLOWED_ORIGINS", tc.raw)
			cfg, err := config.Load(missing)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(cfg.AllowedOrigins, tc.want) {
				t.Errorf("AllowedOrigins = %v, muốn %v", cfg.AllowedOrigins, tc.want)
			}
		})
	}
}

// Quên đặt APP_ALLOWED_ORIGINS khi deploy mà mặc định localhost thì trình duyệt thật (gửi Origin của frontend) bị 403 ở
// /logout và /refresh. Không đặt thì lấy origin của APP_BASE_URL (địa chỉ frontend); đặt thì dùng đúng giá trị đã đặt.
func TestLoad_AllowedOriginsDefaultsToAppBaseURLOrigin(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.env")
	cases := []struct {
		baseURL, allowed string
		want             []string
	}{
		{"https://DVC.example.gov.vn:443/cong-dan/", "", []string{"https://dvc.example.gov.vn"}},
		{"http://localhost:3000", "", []string{"http://localhost:3000"}},
		{"http://[::1]:3000", "   ", []string{"http://[::1]:3000"}},
		{"https://dvc.example.gov.vn", "https://admin.example.gov.vn", []string{"https://admin.example.gov.vn"}},
	}
	for _, tc := range cases {
		t.Run(tc.baseURL+"|"+tc.allowed, func(t *testing.T) {
			setRequiredEnv(t)
			t.Setenv("APP_BASE_URL", tc.baseURL)
			t.Setenv("APP_ALLOWED_ORIGINS", tc.allowed)
			cfg, err := config.Load(missing)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(cfg.AllowedOrigins, tc.want) {
				t.Errorf("AllowedOrigins = %v, muốn %v", cfg.AllowedOrigins, tc.want)
			}
		})
	}
}
