package config_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/config"
)

func TestLoad_EmailTransport(t *testing.T) {
	setRequiredEnv(t)
	missing := filepath.Join(t.TempDir(), "missing.env")
	for in, want := range map[string]config.EmailTransport{
		"": config.EmailTransportQueue, "queue": config.EmailTransportQueue, " Queue ": config.EmailTransportQueue,
		"memory": config.EmailTransportMemory, "MEMORY": config.EmailTransportMemory,
	} {
		t.Setenv("EMAIL_TRANSPORT", in)
		if cfg, err := config.Load(missing); err != nil || cfg.EmailTransport != want {
			t.Errorf("EMAIL_TRANSPORT=%q: transport = %q, err = %v; muốn %q", in, cfg.EmailTransport, err, want)
		}
	}
	for _, bad := range []string{"smtp", "queued", "none"} {
		t.Setenv("EMAIL_TRANSPORT", bad)
		if _, err := config.Load(missing); err == nil || !strings.Contains(err.Error(), "EMAIL_TRANSPORT") {
			t.Errorf("EMAIL_TRANSPORT=%q: err = %v; muốn lỗi nêu tên biến", bad, err)
		}
	}
}
