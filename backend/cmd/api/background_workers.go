package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/config"
	"github.com/awesome-academy/quoi_golang/backend/internal/emailresult"
	"github.com/awesome-academy/quoi_golang/backend/internal/jobs"
	"github.com/awesome-academy/quoi_golang/backend/internal/outbox"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
)

const (
	// relayStopTimeout là hạn chờ relay outbox dừng: hạn publish của lô (5s) + thời gian ghi kết quả.
	relayStopTimeout = 7 * time.Second
	// emailedStopTimeout là hạn chờ consumer notification.emailed xử lý nốt message đang chạy (≤ 15s transaction).
	emailedStopTimeout = 15 * time.Second
)

// newNotificationDelivery chọn cách gửi email thông báo theo EMAIL_TRANSPORT: memory = API tự gửi qua outbox email + SMTP;
// queue = ghi khối email vào event, notification-service gửi. Email tài khoản không qua đây (luôn từ API).
func newNotificationDelivery(cfg config.Config, db *gorm.DB, emailOutbox *services.EmailOutbox) services.NotificationDelivery {
	if cfg.EmailTransport == config.EmailTransportMemory {
		return services.NewNotificationEmailer(emailOutbox, cfg.AppBaseURL, repository.NewApplicationStore(db),
			services.NewActivityLogService(repository.NewActivityLogRepository(db)))
	}
	return services.NewQueueNotificationDelivery(cfg.AppBaseURL)
}

// backgroundWorkers là các việc nền của API ngoài HTTP: dọn tệp mồ côi, relay + janitor outbox, consumer
// notification.emailed.
type backgroundWorkers struct {
	stopSweep func()
	stopRelay func()
	relayDone chan struct{}
	emailed   *emailresult.Consumer
}

// startBackgroundWorkers chạy mọi việc nền. Relay và consumer nối lười: RabbitMQ tắt thì API vẫn chạy, event nằm chờ trong
// outbox (theo dõi qua outbox_lag_seconds của /api/health). Consumer chạy ở CẢ HAI chế độ để xử lý nốt message còn lại khi
// đổi chế độ.
func startBackgroundWorkers(cfg config.Config, db *gorm.DB, storageRoot string) *backgroundWorkers {
	sweepCtx, stopSweep := context.WithCancel(context.Background())
	go jobs.NewStorageSweeper(db, storageRoot).Run(sweepCtx)

	relayCtx, stopRelay := context.WithCancel(context.Background())
	w := &backgroundWorkers{stopSweep: stopSweep, stopRelay: stopRelay, relayDone: make(chan struct{})}
	topology := rabbitmq.DurableTopology(events.Exchange)
	go func() {
		defer close(w.relayDone)
		outbox.NewRelay(db, outbox.NewAMQPPublisher(cfg.RabbitMQURL, connectionName("api"), topology)).Run(relayCtx)
	}()
	go outbox.NewJanitor(db).Run(relayCtx)

	applier := services.NewNotificationEmailedService(repository.NewApplicationStore(db),
		services.NewActivityLogService(repository.NewActivityLogRepository(db)))
	w.emailed = emailresult.New(emailresult.Config{
		URL: cfg.RabbitMQURL, ConnName: connectionName("api-emailed"), Topology: topology, Queue: events.QueueAPIEmailed,
	}, applier)
	w.emailed.Start()
	return w
}

// stopSweeper dừng việc dọn tệp cùng lúc HTTP dừng.
func (w *backgroundWorkers) stopSweeper() { w.stopSweep() }

// stopAfterHTTP dừng relay rồi consumer (HTTP đã dừng nên không còn event mới). Relay làm xong lô đang chạy (≤ 5s publish +
// DB) rồi đóng kết nối; quá relayStopTimeout (DB treo) thì thôi chờ: lô dở rollback khi đóng kết nối DB, các event đó được
// gửi lại sau. Consumer ngừng nhận và chờ message đang xử lý ack.
func (w *backgroundWorkers) stopAfterHTTP() {
	w.stopRelay()
	select {
	case <-w.relayDone:
	case <-time.After(relayStopTimeout):
		log.Printf("relay outbox chưa dừng sau %s, bỏ qua (lô dở sẽ được gửi lại)", relayStopTimeout)
	}
	w.emailed.Stop(emailedStopTimeout)
}

// connectionName là tên kết nối hiện trong tab Connections của RabbitMQ UI, phân biệt các instance API và vai trò.
func connectionName(role string) string {
	host, _ := os.Hostname()
	return fmt.Sprintf("%s-%s-%d", role, host, os.Getpid())
}
