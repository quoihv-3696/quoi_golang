// Command dlq-redrive chuyển mọi email đang park trong psms.email.dlq về psms.email để notification-service gửi lại (dùng
// sau khi sửa nguyên nhân lỗi, vd. SMTP hồi phục): `make dlq-redrive`. In ra số message đã chuyển.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/config"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/email"
)

const dialTimeout = 5 * time.Second

func main() {
	cfg, err := config.Load(".env")
	if err != nil {
		log.Fatalf("cấu hình: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	conn, err := amqp.DialConfig(cfg.RabbitMQURL, amqp.Config{Dial: amqp.DefaultDial(dialTimeout)})
	if err != nil {
		log.Fatalf("kết nối RabbitMQ: %v (đã chạy `make up` chưa?)", err)
	}
	defer func() { _ = conn.Close() }()

	moved, err := email.RedriveDLQ(ctx, conn, events.QueueEmail)
	fmt.Printf("đã chuyển %d message từ DLQ về %s\n", moved, events.QueueEmail)
	if err != nil {
		log.Fatalf("redrive dừng giữa chừng: %v", err)
	}
}
