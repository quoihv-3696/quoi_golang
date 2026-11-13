package config_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/config"
)

func TestLoad_AppBaseURL(t *testing.T) {
	tests := []struct {
		raw, want string
		wantErr   bool
	}{
		{"", "http://localhost:3000", false},
		{"https://dvc.example.gov.vn", "https://dvc.example.gov.vn", false},
		{"https://dvc.example.gov.vn/", "https://dvc.example.gov.vn", false},
		{"http://localhost:3000///", "http://localhost:3000", false},
		{"https://example.com/portal/", "https://example.com/portal", false},
		{"ftp://example.com", "", true},
		{"javascript:alert(1)", "", true},
		{"localhost:3000", "", true},
		{"http://", "", true},
		{"/applications", "", true},
		{"https://example.com?x=1", "", true},
		{"https://example.com/?x=1", "", true},
		{"https://example.com/#frag", "", true},
		{"https://user:pw@example.com", "", true},
		{"https://h/a b", "", true},
		{"https://exa mple.com", "", true},
		{"https://example.com/\tx", "", true},
		{"http://dvc.example.gov.vn", "http://dvc.example.gov.vn", false}, // chỉ cảnh báo, không dừng
	}
	for _, tc := range tests {
		t.Run(tc.raw, func(t *testing.T) {
			setRequiredEnv(t)
			t.Setenv("APP_BASE_URL", tc.raw)
			cfg, err := config.Load(filepath.Join(t.TempDir(), "missing.env"))
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), "APP_BASE_URL") {
					t.Fatalf("err = %v, muốn lỗi nêu APP_BASE_URL", err)
				}
				return
			}
			if err != nil || cfg.AppBaseURL != tc.want {
				t.Fatalf("AppBaseURL = %q, err %v, muốn %q", cfg.AppBaseURL, err, tc.want)
			}
		})
	}
}
