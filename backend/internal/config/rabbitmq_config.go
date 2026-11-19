package config

import (
	"errors"
	"os"
	"strings"

	amqp "github.com/rabbitmq/amqp091-go"
)

// loadRabbitMQURL đọc RABBITMQ_URL (bắt buộc): relay outbox đẩy event qua đây. Relay nối lười nên API vẫn khởi động khi
// RabbitMQ tắt (event nằm chờ trong outbox), nhưng URL sai cú pháp thì relay chỉ log WARN và thử lại mãi, khó nhận ra là
// lỗi cấu hình → chặn lúc khởi động. Lỗi không kèm URL vì có mật khẩu.
func loadRabbitMQURL() (string, error) {
	u := strings.TrimSpace(os.Getenv("RABBITMQ_URL"))
	if u == "" {
		return "", errors.New("thiếu RABBITMQ_URL: đặt trong biến môi trường hoặc file .env (giá trị cho máy local xem .env.example)")
	}
	if _, err := amqp.ParseURI(u); err != nil {
		return "", errors.New("RABBITMQ_URL không hợp lệ: cần dạng amqp://user:pass@host:port/")
	}
	return u, nil
}
