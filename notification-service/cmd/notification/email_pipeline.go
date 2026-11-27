package main

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/awesome-academy/quoi_golang/events/mailer"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/config"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/database"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/email"
)

// emailPipeline gom các phần của đường gửi email: consumer (kèm publisher confirm của nó) gắn vào broker.
type emailPipeline struct {
	consumer *email.Consumer
}

// newEmailPipeline dựng mailer SMTP + publisher + consumer và gắn vào broker (chưa chạy tới khi broker.Run nối được).
// Pool phải có ít nhất EmailWorkers + database.PoolHeadroom kết nối (main mở pool theo đó, xem requiredPoolConns).
func newEmailPipeline(cfg config.Config, pool *pgxpool.Pool, broker *rabbitmq.Conn) (*emailPipeline, error) {
	smtp, err := mailer.NewSMTP(cfg.SMTPAddr, cfg.MailFrom)
	if err != nil {
		return nil, err
	}
	consumer, err := email.NewConsumer(email.Options{Workers: cfg.EmailWorkers, MessageIDDomain: cfg.MailDomain},
		pool, smtp, email.NewPublisher())
	if err != nil {
		return nil, err
	}
	consumer.Attach(broker)
	return &emailPipeline{consumer: consumer}, nil
}

// requiredPoolConns là cỡ pool tối thiểu: mỗi worker giữ một kết nối DB suốt transaction (gồm lúc gửi SMTP, tối đa 10s)
// nên cần thêm kết nối dư cho /health, janitor và ghi dòng "dead" kẻo chúng đói kết nối khi mọi worker đang gửi.
func requiredPoolConns(cfg config.Config) int32 {
	return int32(cfg.EmailWorkers + database.PoolHeadroom)
}
