// Command notification chạy notification-service: nhận event từ RabbitMQ để gửi email (phase 06) và đẩy realtime qua
// WebSocket (phase 07). Phase này dựng khung: cấu hình, DB riêng + migration, kết nối RabbitMQ tự nối lại, /health và
// dừng êm.
package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/labstack/echo/v5"
	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/config"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/database"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/rabbit"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/server"
)

const (
	// httpGracefulTimeout + brokerStopTimeout = 13s: Ctrl+C / SIGTERM thoát trong < 15s kể cả trường hợp xấu nhất.
	httpGracefulTimeout = 10 * time.Second
	// brokerStopTimeout bọc việc dừng RabbitMQ (đóng kết nối tối đa 2s); quá hạn (Run đang chờ bắt tay hoặc chạy hook trên
	// broker treo) thì thoát luôn, kết nối chết theo process.
	brokerStopTimeout = 3 * time.Second
)

func main() {
	cfg, err := config.Load(".env")
	if err != nil {
		log.Fatalf("cấu hình: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("kết nối PostgreSQL: %v (đã chạy `make up && make db-create` chưa?)", err)
	}
	if err := database.Migrate(cfg.DatabaseURL); err != nil {
		pool.Close()
		log.Fatal(err) // lỗi đã có tiền tố "migrate: "
	}

	// RabbitMQ tắt lúc khởi động không chặn service: Run thử nối lại, /health báo "rabbitmq":"down" tới khi nối được.
	broker := rabbit.New(cfg.RabbitMQURL, connectionName())
	// Queue thêm ở phase 06 / 07. Lỗi khai báo đã được Declare log ERROR, lần nối lại sau khai báo lại.
	topology := rabbit.Topology{Exchange: events.Exchange}
	broker.OnConnect(func(conn *amqp.Connection) { _ = topology.Declare(conn) })
	brokerCtx, stopBroker := context.WithCancel(context.Background())
	brokerDone := make(chan struct{})
	go func() {
		defer close(brokerDone)
		broker.Run(brokerCtx)
	}()

	slog.Info("notification-service: http://localhost:" + cfg.Port + "/health")
	sc := echo.StartConfig{Address: ":" + cfg.Port, GracefulTimeout: httpGracefulTimeout}
	err = sc.Start(ctx, server.New(server.Deps{DB: pool, Broker: broker}))

	// Thứ tự dừng: HTTP (xong ở trên) → consumer (phase 06 / 07) → RabbitMQ → DB.
	slog.Info("đang dừng notification-service")
	stopBroker()
	select {
	case <-brokerDone:
	case <-time.After(brokerStopTimeout):
		slog.Warn("dừng kết nối RabbitMQ quá hạn, thoát luôn")
	}
	pool.Close()
	if err != nil {
		log.Fatal(err)
	}
	slog.Info("đã dừng notification-service")
}

// connectionName hiện trong RabbitMQ UI để biết kết nối của instance nào.
func connectionName() string {
	host, _ := os.Hostname()
	return fmt.Sprintf("notification-%s-%d", host, os.Getpid())
}
