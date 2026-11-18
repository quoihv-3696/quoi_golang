// Package config đọc cấu hình notification-service từ biến môi trường (file .env cho máy local).
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/joho/godotenv"
	amqp "github.com/rabbitmq/amqp091-go"
)

const defaultPort = "8081"

type Config struct {
	Port string
	// DatabaseURL là DB riêng của service (notification_service), không phải DB của API.
	DatabaseURL string
	RabbitMQURL string
}

// Load đọc envFile nếu có (biến môi trường đã đặt thì giữ nguyên) rồi kiểm các biến bắt buộc.
func Load(envFile string) (Config, error) {
	if err := godotenv.Load(envFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Config{}, fmt.Errorf("đọc %s: %w", envFile, err)
	}
	cfg := Config{
		Port:        strings.TrimSpace(os.Getenv("PORT")),
		DatabaseURL: strings.TrimSpace(os.Getenv("DATABASE_URL")),
		RabbitMQURL: strings.TrimSpace(os.Getenv("RABBITMQ_URL")),
	}
	if cfg.Port == "" {
		cfg.Port = defaultPort
	}
	if cfg.DatabaseURL == "" {
		return Config{}, missing("DATABASE_URL")
	}
	if cfg.RabbitMQURL == "" {
		return Config{}, missing("RABBITMQ_URL")
	}
	// Kiểm cú pháp lúc khởi động: URL sai thì Run chỉ log WARN và thử lại mãi, khó nhận ra là lỗi cấu hình. Không đưa
	// URL vào lỗi vì có mật khẩu.
	if _, err := amqp.ParseURI(cfg.RabbitMQURL); err != nil {
		return Config{}, errors.New("RABBITMQ_URL không hợp lệ: cần dạng amqp://user:pass@host:port/")
	}
	return cfg, nil
}

func missing(name string) error {
	return fmt.Errorf("thiếu %s: đặt trong biến môi trường hoặc file .env (giá trị cho máy local xem .env.example)", name)
}
