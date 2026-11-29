package realtime

import (
	"fmt"
	"log/slog"
	"sync/atomic"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
)

const (
	pushQueueTTLMillis = 10_000 // event push cũ hơn 10s vô nghĩa (client đã resync / sẽ lấy lại qua REST)
	pushQueueMaxLength = 1000
)

// PushConsumer nhận event push từ RabbitMQ qua queue riêng của instance này (exclusive, auto-delete, không bền: mất khi
// instance mất kết nối) và đưa vào Hub. Mỗi instance gateway có queue riêng nên mọi instance đều nhận event.
type PushConsumer struct {
	hub      *Hub
	exchange string
	connects atomic.Int32
}

// NewPushConsumer: exchange rỗng dùng events.Exchange (test dùng exchange riêng).
func NewPushConsumer(hub *Hub, exchange string) *PushConsumer {
	if exchange == "" {
		exchange = events.Exchange
	}
	return &PushConsumer{hub: hub, exchange: exchange}
}

// Connects là số lần dựng consumer thành công (lần nối đầu = 1): /health hoặc test chờ consumer sẵn sàng bằng số này.
func (p *PushConsumer) Connects() int { return int(p.connects.Load()) }

// Attach gắn consumer vào broker; gọi trước broker.Run.
func (p *PushConsumer) Attach(broker *rabbitmq.Conn) { broker.OnConnect(p.onConnect) }

// onConnect chạy sau mỗi lần nối (trên goroutine của Run nên chỉ khai báo + mở consumer rồi trả về ngay). Khai báo lỗi thì
// đóng kết nối để Run nối lại (backoff) thay vì để instance không nhận push mãi. Từ lần nối thứ hai: event có thể đã lỡ
// trong lúc mất kết nối nên báo mọi client resync.
func (p *PushConsumer) onConnect(conn *amqp.Connection) {
	deliveries, err := p.declareAndConsume(conn)
	if err != nil {
		slog.Error("ws: dựng consumer push lỗi, nối lại RabbitMQ", slog.Any("error", err))
		_ = conn.Close()
		return
	}
	go func() {
		for d := range deliveries {
			p.handlePush(d.Body)
		}
	}()
	if p.connects.Add(1) > 1 {
		p.hub.Broadcast(resyncMessage)
	}
}

// declareAndConsume khai báo exchange (đúng tham số bên publish) + queue riêng bind events.PushKeys rồi consume autoAck.
func (p *PushConsumer) declareAndConsume(conn *amqp.Connection) (<-chan amqp.Delivery, error) {
	ch, err := conn.Channel()
	if err != nil {
		return nil, fmt.Errorf("mở channel: %w", err)
	}
	if err := ch.ExchangeDeclare(p.exchange, events.ExchangeKind, true, false, false, false, nil); err != nil {
		return nil, fmt.Errorf("khai báo exchange %s: %w", p.exchange, err)
	}
	// RabbitMQ 4 từ chối queue vừa không bền vừa không exclusive: queue này exclusive + auto-delete, tên do broker đặt.
	q, err := ch.QueueDeclare("", false, true, true, false, amqp.Table{
		"x-message-ttl": int32(pushQueueTTLMillis), "x-max-length": int32(pushQueueMaxLength)})
	if err != nil {
		return nil, fmt.Errorf("khai báo queue push: %w", err)
	}
	for _, key := range events.PushKeys {
		if err := ch.QueueBind(q.Name, key, p.exchange, false, nil); err != nil {
			return nil, fmt.Errorf("bind %s: %w", key, err)
		}
	}
	deliveries, err := ch.Consume(q.Name, "", true, true, false, false, nil)
	if err != nil {
		return nil, fmt.Errorf("consume %s: %w", q.Name, err)
	}
	return deliveries, nil
}
