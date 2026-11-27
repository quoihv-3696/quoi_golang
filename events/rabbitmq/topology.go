package rabbitmq

import (
	"errors"
	"fmt"
	"log/slog"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events"
)

// Queue là một queue bền của service: tên, routing key nhận từ exchange (events.QueueBinding) và args (vd. DLX, TTL).
type Queue struct {
	events.QueueBinding
	Args amqp.Table
}

// Topology là topic exchange bền (events.Exchange; test dùng tên riêng) và các queue bền service cần.
type Topology struct {
	Exchange string
	Queues   []Queue
}

// Declare khai báo exchange rồi từng queue kèm binding, mỗi queue trên một channel riêng: queue đã tồn tại với args khác
// thì broker đóng channel (PRECONDITION_FAILED), channel riêng giữ cho lỗi đó không chặn các queue còn lại. Khai báo lại
// đúng args là no-op nên gọi được sau mỗi lần nối lại. Lỗi được log ERROR (kèm args mong đợi) và trả về gộp.
func (t Topology) Declare(conn *amqp.Connection) error {
	err := withChannel(conn, func(ch *amqp.Channel) error {
		return ch.ExchangeDeclare(t.Exchange, events.ExchangeKind, true, false, false, false, nil)
	})
	if err != nil {
		slog.Error("khai báo exchange RabbitMQ lỗi", slog.String("exchange", t.Exchange), slog.Any("error", err))
		return fmt.Errorf("khai báo exchange %s: %w", t.Exchange, err)
	}
	var errs []error
	for _, q := range t.Queues {
		if err := withChannel(conn, func(ch *amqp.Channel) error { return t.declareQueue(ch, q) }); err != nil {
			slog.Error("khai báo queue RabbitMQ lỗi", slog.String("queue", q.Queue), slog.Any("want_args", q.Args),
				slog.Any("keys", q.Keys), slog.Any("error", err))
			errs = append(errs, fmt.Errorf("khai báo queue %s: %w", q.Queue, err))
		}
	}
	return errors.Join(errs...)
}

func (t Topology) declareQueue(ch *amqp.Channel, q Queue) error {
	if _, err := ch.QueueDeclare(q.Queue, true, false, false, false, q.Args); err != nil {
		return err
	}
	for _, key := range q.Keys {
		if err := ch.QueueBind(q.Queue, key, t.Exchange, false, nil); err != nil {
			return fmt.Errorf("bind %s: %w", key, err)
		}
	}
	return nil
}

func withChannel(conn *amqp.Connection, fn func(*amqp.Channel) error) error {
	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	defer func() { _ = ch.Close() }() // channel đã bị broker đóng (lỗi khai báo) thì Close báo lỗi, bỏ qua
	return fn(ch)
}
