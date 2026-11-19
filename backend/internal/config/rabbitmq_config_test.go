package config_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/config"
)

// Thiếu hoặc sai cú pháp RABBITMQ_URL thì dừng lúc khởi động (relay chỉ log rồi thử lại mãi); lỗi không lộ mật khẩu.
func TestLoad_RequiresValidRabbitMQURL(t *testing.T) {
	setRequiredEnv(t)
	missing := filepath.Join(t.TempDir(), "missing.env")
	for _, bad := range []string{"", "   ", "http://psms:s3cret@localhost:5673/", "amqp://psms:s3cret@localhost:port/"} {
		t.Setenv("RABBITMQ_URL", bad)
		_, err := config.Load(missing)
		if err == nil || !strings.Contains(err.Error(), "RABBITMQ_URL") || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("RABBITMQ_URL=%q: err = %v; muốn lỗi nêu RABBITMQ_URL, không lộ mật khẩu", bad, err)
		}
	}
	t.Setenv("RABBITMQ_URL", " amqp://psms:psms@rabbitmq:5672/ ")
	if cfg, err := config.Load(missing); err != nil || cfg.RabbitMQURL != "amqp://psms:psms@rabbitmq:5672/" {
		t.Fatalf("RabbitMQURL = %q, err = %v", cfg.RabbitMQURL, err)
	}
}
