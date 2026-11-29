// Command notification chạy notification-service: nhận notification.created từ RabbitMQ để gửi email (retry, DLQ, phát
// notification.emailed) và đẩy realtime qua WebSocket (GET /ws). Gồm cấu hình, DB riêng + migration, kết nối RabbitMQ tự
// nối lại, consumer email, gateway WebSocket, /health và dừng êm.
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

	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/config"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/database"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/idempotency"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/server"
)

const (
	// httpGracefulTimeout + brokerStopTimeout = 13s: Ctrl+C / SIGTERM thoát trong < 15s kể cả trường hợp xấu nhất.
	httpGracefulTimeout = 10 * time.Second
	// brokerStopTimeout bọc việc dừng RabbitMQ (đóng kết nối tối đa 2s); quá hạn (Run đang chờ bắt tay hoặc chạy hook trên
	// broker treo) thì thoát luôn, kết nối chết theo process.
	brokerStopTimeout = 3 * time.Second
	// consumerStopTimeout là thời gian chờ email đang gửi dở xong trước khi hủy; quá hạn thì message chưa ack được
	// broker giao lại.
	consumerStopTimeout = 20 * time.Second
)

func main() {
	cfg, err := config.Load(".env")
	if err != nil {
		log.Fatalf("cấu hình: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.OpenSized(ctx, cfg.DatabaseURL, requiredPoolConns(cfg))
	if err != nil {
		log.Fatalf("kết nối PostgreSQL: %v (đã chạy `make up && make db-create` chưa?)", err)
	}
	if err := database.Migrate(cfg.DatabaseURL); err != nil {
		pool.Close()
		log.Fatal(err) // lỗi đã có tiền tố "migrate: "
	}

	// RabbitMQ tắt lúc khởi động không chặn service: Run thử nối lại, /health báo "rabbitmq":"down" tới khi nối được.
	broker := rabbitmq.New(cfg.RabbitMQURL, connectionName())
	// Consumer email gắn hook khai báo topology + chạy worker vào broker: phải gắn trước Run.
	pipeline, err := newEmailPipeline(cfg, pool, broker)
	if err != nil {
		pool.Close()
		log.Fatal(err)
	}
	rt, err := newRealtimePipeline(cfg, broker)
	if err != nil {
		pool.Close()
		log.Fatal(err)
	}
	brokerCtx, stopBroker := context.WithCancel(context.Background())
	brokerDone := make(chan struct{})
	go func() {
		defer close(brokerDone)
		broker.Run(brokerCtx)
	}()

	janitorCtx, stopJanitor := context.WithCancel(context.Background())
	janitorDone := make(chan struct{})
	go func() {
		defer close(janitorDone)
		idempotency.RunJanitor(janitorCtx, pool)
	}()

	slog.Info("notification-service: http://localhost:" + cfg.Port + "/health")
	sc := echo.StartConfig{Address: ":" + cfg.Port, GracefulTimeout: httpGracefulTimeout}
	err = sc.Start(ctx, server.New(server.Deps{DB: pool, Broker: broker, Email: pipeline.consumer,
		Realtime: rt.hub, WS: rt.gateway.Handle}))

	// Thứ tự dừng: HTTP (xong ở trên) → socket WebSocket (đóng 1001) → consumer email (chờ việc đang làm, message dở tự
	// được giao lại) → RabbitMQ → DB.
	slog.Info("đang dừng notification-service")
	rt.stop()
	pipeline.consumer.Stop(consumerStopTimeout)
	stopJanitor()
	<-janitorDone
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
