package config_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/notification-service/internal/config"
)

const redisURL = "redis://localhost:6381/0"

// realtimeEnv đặt cấu hình gateway hợp lệ (các test khác chỉ cần Load qua).
func realtimeEnv(t *testing.T) ed25519.PublicKey {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("JWT_PUBLIC_KEY", base64.StdEncoding.EncodeToString(pub))
	t.Setenv("REDIS_URL", redisURL)
	t.Setenv("WS_ALLOWED_ORIGINS", "http://localhost:3000")
	return pub
}

func TestLoad_Realtime(t *testing.T) {
	baseEnv(t)
	pub := realtimeEnv(t)
	t.Setenv("WS_ALLOWED_ORIGINS", " http://localhost:3000 , HTTPS://App.Example.gov.vn:443 ")
	cfg, err := config.Load(noEnvFile(t))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.JWTPublicKey.Equal(pub) || cfg.RedisURL != redisURL {
		t.Fatalf("cfg = %+v", cfg)
	}
	if got := strings.Join(cfg.WSAllowedOrigins, "|"); got != "http://localhost:3000|https://app.example.gov.vn" {
		t.Fatalf("origins = %q", got)
	}
}

func TestLoad_RealtimeRejectsBadSettings(t *testing.T) {
	for _, tc := range []struct{ name, key, value, want string }{
		{"thiếu key", "JWT_PUBLIC_KEY", "", "JWT_PUBLIC_KEY"},
		{"key sai", "JWT_PUBLIC_KEY", "bm90LWEta2V5", "JWT_PUBLIC_KEY"},
		{"thiếu redis", "REDIS_URL", "", "REDIS_URL"},
		{"redis sai scheme", "REDIS_URL", "http://localhost:6379", "REDIS_URL"},
		{"origins rỗng", "WS_ALLOWED_ORIGINS", "", "WS_ALLOWED_ORIGINS"},
		{"origins chỉ dấu phẩy", "WS_ALLOWED_ORIGINS", " , ", "WS_ALLOWED_ORIGINS"},
		{"origins *", "WS_ALLOWED_ORIGINS", "*", "WS_ALLOWED_ORIGINS"},
		{"origins có *", "WS_ALLOWED_ORIGINS", "http://localhost:3000,*", "WS_ALLOWED_ORIGINS"},
		{"origins có đường dẫn", "WS_ALLOWED_ORIGINS", "http://x/path", "WS_ALLOWED_ORIGINS"},
		{"origins scheme lạ", "WS_ALLOWED_ORIGINS", "ftp://x", "WS_ALLOWED_ORIGINS"},
		{"origins thiếu scheme", "WS_ALLOWED_ORIGINS", "localhost:3000", "WS_ALLOWED_ORIGINS"},
		{"origins có query", "WS_ALLOWED_ORIGINS", "http://x?a=1", "WS_ALLOWED_ORIGINS"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			baseEnv(t)
			t.Setenv(tc.key, tc.value)
			if _, err := config.Load(noEnvFile(t)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v; muốn lỗi nhắc %s", err, tc.want)
			}
		})
	}
}
