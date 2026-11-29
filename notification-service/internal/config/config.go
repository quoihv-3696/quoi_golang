// Package config đọc cấu hình notification-service từ biến môi trường (file .env cho máy local).
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net/mail"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events/mailer"
)

const (
	defaultPort = "8081"
	// Mặc định SMTP / MAIL_FROM giống API (backend/internal/config) để hai bên cùng trỏ Mailpit khi dev.
	defaultSMTPAddr     = "localhost:1025"
	defaultMailFrom     = "Dịch vụ công <no-reply@dvc.local>"
	defaultEmailWorkers = 4
	maxEmailWorkers     = 32
)

type Config struct {
	Port string
	// DatabaseURL là DB riêng của service (notification_service), không phải DB của API.
	DatabaseURL string
	RabbitMQURL string
	SMTPAddr    string
	MailFrom    string
	// MailDomain là phần domain của MailFrom, dùng dựng Message-ID.
	MailDomain string
	// EmailWorkers là số worker gửi email song song; mỗi worker giữ một kết nối DB trong lúc gửi nên main tự nâng cỡ pool
	// lên ít nhất EmailWorkers + 2 (pool_max_conns lớn hơn trong DATABASE_URL được giữ nguyên).
	EmailWorkers int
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
	cfg.SMTPAddr = envOr("SMTP_ADDR", defaultSMTPAddr)
	cfg.MailFrom = envOr("MAIL_FROM", defaultMailFrom)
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
	addr, err := mail.ParseAddress(cfg.MailFrom)
	if err != nil {
		return Config{}, fmt.Errorf("MAIL_FROM không hợp lệ: cần dạng \"Tên <email>\" hoặc email: %w", err)
	}
	cfg.MailDomain = addr.Address[strings.LastIndex(addr.Address, "@")+1:]
	// Domain mà mailer không chấp nhận làm Message-ID (unicode, ký tự lạ) sẽ làm MỌI email bị park: báo ngay lúc khởi động.
	if !mailer.ValidMessageIDDomain(cfg.MailDomain) {
		return Config{}, fmt.Errorf("MAIL_FROM có domain %q không dùng được làm Message-ID: chỉ ký tự ASCII in được, không khoảng trắng",
			cfg.MailDomain)
	}
	if cfg.EmailWorkers, err = emailWorkers(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func envOr(name, def string) string {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	return def
}

func emailWorkers() (int, error) {
	raw := strings.TrimSpace(os.Getenv("EMAIL_WORKERS"))
	if raw == "" {
		return defaultEmailWorkers, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > maxEmailWorkers {
		return 0, fmt.Errorf("EMAIL_WORKERS=%q không hợp lệ: cần số nguyên 1..%d", raw, maxEmailWorkers)
	}
	return n, nil
}

func missing(name string) error {
	return fmt.Errorf("thiếu %s: đặt trong biến môi trường hoặc file .env (giá trị cho máy local xem .env.example)", name)
}
