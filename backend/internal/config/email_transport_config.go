package config

import (
	"fmt"
	"os"
	"strings"
)

// EmailTransport là cách gửi email của thông báo công dân (EMAIL_TRANSPORT).
type EmailTransport string

const (
	// EmailTransportQueue: API ghi khối email vào event notification.created, notification-service gửi (retry / DLQ) rồi
	// báo lại bằng notification.emailed. Mặc định.
	EmailTransportQueue EmailTransport = "queue"
	// EmailTransportMemory: API tự gửi trong tiến trình qua SMTP (hành vi trước phase 06).
	EmailTransportMemory EmailTransport = "memory"
)

// loadEmailTransport đọc EMAIL_TRANSPORT (mặc định queue). Giá trị lạ là lỗi khởi động: gõ sai mà âm thầm rơi về một chế
// độ khác thì email thông báo có thể không ai gửi.
func loadEmailTransport() (EmailTransport, error) {
	switch v := strings.ToLower(strings.TrimSpace(os.Getenv("EMAIL_TRANSPORT"))); EmailTransport(v) {
	case "", EmailTransportQueue:
		return EmailTransportQueue, nil
	case EmailTransportMemory:
		return EmailTransportMemory, nil
	default:
		return "", fmt.Errorf("EMAIL_TRANSPORT không hợp lệ: %q (chỉ nhận memory hoặc queue)", v)
	}
}
