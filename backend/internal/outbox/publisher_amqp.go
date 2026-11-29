package outbox

import (
	"context"
	"errors"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
)

const (
	// dialTimeout là hạn TCP + bắt tay AMQP: broker nhận kết nối mà không trả lời thì không treo relay.
	dialTimeout = 5 * time.Second
	heartbeat   = 10 * time.Second
	// closeGrace là hạn đóng êm connection (Close, lúc lỗi / dừng). CloseDeadline đặt hạn lên socket nên gỡ được cả write
	// đang nghẽn (publish của amqp091 chỉ kiểm ctx TRƯỚC khi ghi — spike phase 04).
	closeGrace = 500 * time.Millisecond
	// returnsBuffer lớn hơn lô (batchSize là hằng số nên luôn đủ): broker trả lại (basic.return) TRƯỚC ack, goroutine đọc
	// của amqp091 gửi vào channel này rồi mới xử lý ack; đầy thì nó nghẽn và mọi ack phía sau bị kẹt. Mỗi lô đọc hết.
	returnsBuffer = 4 * batchSize
)

// AMQPPublisher gửi message lên một topic exchange qua MỘT connection + channel ở chế độ confirm, mandatory = true. Nối
// lười (Connect) và đóng hẳn khi có lỗi kết nối hoặc lô quá hạn; lô sau nối lại. Chỉ relay dùng, không an toàn khi
// gọi đồng thời.
type AMQPPublisher struct {
	url      string
	cfg      amqp.Config
	exchange string
	// topology được khai báo mỗi lần nối, TRƯỚC khi publish: queue bền (psms.email, ...) luôn tồn tại nên message bền
	// không bị broker trả lại chỉ vì consumer chưa chạy lần nào.
	topology rabbitmq.Topology

	conn    *amqp.Connection
	ch      *amqp.Channel
	returns chan amqp.Return
}

// NewAMQPPublisher dựng publisher tới url, chưa nối; name hiện trong tab Connections của RabbitMQ UI. topology là exchange +
// queue bền khai báo lúc nối (production: rabbitmq.DurableTopology(events.Exchange); test truyền tên riêng để không động
// vào queue psms.* của broker dùng chung).
func NewAMQPPublisher(url, name string, topology rabbitmq.Topology) *AMQPPublisher {
	props := amqp.NewConnectionProperties()
	props.SetClientConnectionName(name)
	return &AMQPPublisher{url: url, exchange: topology.Exchange, topology: topology,
		cfg: amqp.Config{Heartbeat: heartbeat, Properties: props, Dial: amqp.DefaultDial(dialTimeout)}}
}

// Connect nối (nếu chưa có kết nối sống), mở channel confirm, nghe basic.return và khai báo exchange (bền, idempotent,
// cùng tham số với notification-service). Lỗi thì đóng phần đã mở.
func (p *AMQPPublisher) Connect(context.Context) error {
	if p.conn != nil && !p.conn.IsClosed() && p.ch != nil && !p.ch.IsClosed() {
		return nil
	}
	p.Close()
	conn, err := amqp.DialConfig(p.url, p.cfg)
	if err != nil {
		return fmt.Errorf("nối RabbitMQ: %w", err)
	}
	p.conn = conn
	if err := p.open(); err != nil {
		p.Close()
		return err
	}
	return nil
}

func (p *AMQPPublisher) open() error {
	ch, err := p.conn.Channel()
	if err != nil {
		return fmt.Errorf("mở channel: %w", err)
	}
	p.ch = ch
	if err := ch.Confirm(false); err != nil {
		return fmt.Errorf("bật publisher confirms: %w", err)
	}
	if err := ch.ExchangeDeclare(p.exchange, events.ExchangeKind, true, false, false, false, nil); err != nil {
		return fmt.Errorf("khai báo exchange %s: %w", p.exchange, err)
	}
	p.returns = ch.NotifyReturn(make(chan amqp.Return, returnsBuffer))
	// Declare tự log lỗi từng queue; trả về lỗi để relay chờ backoff thay vì publish khi queue bền chưa có.
	if err := p.topology.Declare(p.conn); err != nil {
		return fmt.Errorf("khai báo topology: %w", err)
	}
	return nil
}

// PublishBatch gửi cả lô rồi chờ confirm, tất cả trong hạn ctx. Kết quả theo đúng thứ tự msgs; message chưa kịp gửi giữ
// NotSent. Trả lỗi (kèm đóng connection) khi kết nối hỏng giữa lô hoặc lô quá hạn: hết hạn thì CloseDeadline gỡ cả write
// đang nghẽn, các confirm còn chờ thành ack = false.
func (p *AMQPPublisher) PublishBatch(ctx context.Context, msgs []Message) ([]Result, error) {
	results := make([]Result, len(msgs))
	if p.ch == nil {
		return results, errors.New("publisher chưa kết nối")
	}
	// Hết hạn lô: đặt hạn socket = ngay lúc này. Broker không đọc nữa thì chờ bắt tay đóng (close-ok) cũng vô ích, mỗi
	// mili giây chờ là thêm thời gian giữ khóa row.
	conn := p.conn
	stop := context.AfterFunc(ctx, func() { _ = conn.CloseDeadline(time.Now()) })
	defer stop()

	confirms := make([]*amqp.DeferredConfirmation, len(msgs))
	var failure error
	for i, m := range msgs {
		dc, err := p.ch.PublishWithDeferredConfirmWithContext(ctx, p.exchange, m.Type, true, false, amqp.Publishing{
			ContentType: "application/json", DeliveryMode: amqp.Persistent, MessageId: m.ID, Type: m.Type,
			Timestamp: m.OccurredAt, Body: m.Body,
		})
		if err != nil {
			failure = fmt.Errorf("publish: %w", err)
			break
		}
		confirms[i] = dc
	}
	for i, dc := range confirms {
		if dc != nil {
			results[i] = waitConfirm(ctx, dc)
		}
	}
	p.markReturned(msgs, results)
	if failure == nil && ctx.Err() != nil {
		failure = fmt.Errorf("lô quá hạn: %w", ctx.Err())
	}
	if failure != nil {
		p.Close()
	}
	return results, failure
}

// waitConfirm chờ confirm trong hạn ctx. Kiểm Done trước: confirm đã tới thì lấy kết quả thật, không để select chọn ngẫu
// nhiên giữa confirm và ctx cùng sẵn sàng.
func waitConfirm(ctx context.Context, dc *amqp.DeferredConfirmation) Result {
	select {
	case <-dc.Done():
	default:
		select {
		case <-dc.Done():
		case <-ctx.Done():
			return Result{Outcome: Unconfirmed, Err: ctx.Err()}
		}
	}
	if dc.Acked() {
		return Result{Outcome: Acked}
	}
	// ack = false: broker nack, hoặc channel đóng trước khi confirm tới (amqp091 đóng mọi confirm đang chờ là nack).
	if ctx.Err() != nil {
		return Result{Outcome: Unconfirmed, Err: ctx.Err()}
	}
	return Result{Outcome: Nacked}
}

// markReturned đánh dấu message bị broker trả lại (không queue nào nhận). basic.return tới trước ack của cùng message nên
// mọi return của lô đã nằm sẵn trong buffer khi các confirm xong.
func (p *AMQPPublisher) markReturned(msgs []Message, results []Result) {
	index := make(map[string]int, len(msgs))
	for i, m := range msgs {
		index[m.ID] = i
	}
	for {
		select {
		case r, ok := <-p.returns:
			if !ok {
				return
			}
			if i, found := index[r.MessageId]; found {
				results[i].Returned = true
				results[i].Err = fmt.Errorf("%d %s", r.ReplyCode, r.ReplyText)
			}
		default:
			return
		}
	}
}

// Close đóng channel và connection (nếu còn mở; tối đa closeGrace); lần Connect sau nối lại.
func (p *AMQPPublisher) Close() {
	if p.conn != nil && !p.conn.IsClosed() {
		_ = p.conn.CloseDeadline(time.Now().Add(closeGrace))
	}
	p.conn, p.ch, p.returns = nil, nil, nil
}
