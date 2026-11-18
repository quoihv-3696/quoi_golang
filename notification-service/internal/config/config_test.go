package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/notification-service/internal/config"
)

const (
	dbURL     = "postgres://u:p@localhost:5434/notification_service?sslmode=disable"
	rabbitURL = "amqp://psms:psms@localhost:5673/"
)

// noEnvFile trả đường dẫn .env không tồn tại để test chỉ đọc biến môi trường.
func noEnvFile(t *testing.T) string { return filepath.Join(t.TempDir(), ".env") }

func TestLoad_DefaultsAndRequired(t *testing.T) {
	t.Setenv("PORT", "")
	t.Setenv("DATABASE_URL", dbURL)
	t.Setenv("RABBITMQ_URL", rabbitURL)
	cfg, err := config.Load(noEnvFile(t))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != "8081" || cfg.DatabaseURL != dbURL || cfg.RabbitMQURL != rabbitURL {
		t.Fatalf("cfg = %+v", cfg)
	}

	for _, name := range []string{"DATABASE_URL", "RABBITMQ_URL"} {
		t.Run("thiếu "+name, func(t *testing.T) {
			t.Setenv(name, "")
			if _, err := config.Load(noEnvFile(t)); err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("err = %v; muốn lỗi nhắc %s", err, name)
			}
		})
	}
}

// RABBITMQ_URL sai cú pháp bị chặn lúc khởi động, lỗi không lộ mật khẩu trong URL.
func TestLoad_RejectsInvalidRabbitURL(t *testing.T) {
	t.Setenv("DATABASE_URL", dbURL)
	t.Setenv("RABBITMQ_URL", "http://psms:secret-pass@localhost:5673/")
	_, err := config.Load(noEnvFile(t))
	if err == nil || strings.Contains(err.Error(), "secret-pass") {
		t.Fatalf("err = %v; muốn lỗi không chứa mật khẩu", err)
	}
}

// Giá trị trong .env được đọc khi biến môi trường chưa đặt; biến môi trường đã đặt thì thắng.
func TestLoad_ReadsEnvFile(t *testing.T) {
	t.Setenv("PORT", "9000")
	for _, name := range []string{"DATABASE_URL", "RABBITMQ_URL"} {
		t.Setenv(name, "") // đăng ký khôi phục giá trị cũ sau test
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(t.TempDir(), ".env")
	content := "PORT=7000\nDATABASE_URL=" + dbURL + "\nRABBITMQ_URL=" + rabbitURL + "\n"
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(file)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != "9000" || cfg.DatabaseURL != dbURL || cfg.RabbitMQURL != rabbitURL {
		t.Fatalf("cfg = %+v", cfg)
	}
}
