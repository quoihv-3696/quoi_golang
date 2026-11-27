package email_test

import (
	"context"
	"errors"
	"testing"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq/rabbittest"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/email"
)

func attachedPublisher(t *testing.T) *email.Publisher {
	t.Helper()
	pub := email.NewPublisher()
	if err := pub.Attach(rabbittest.Dial(t)); err != nil {
		t.Fatal(err)
	}
	return pub
}

func TestPublisher_ConfirmsRoutableAndReturnsUnroutable(t *testing.T) {
	h := newHarness(t, 0, nil)
	h.declareTopology()
	pub := attachedPublisher(t)
	ctx := context.Background()
	msg := amqp.Publishing{ContentType: "application/json", DeliveryMode: amqp.Persistent, Body: []byte("{}")}

	if err := pub.Publish(ctx, h.exchange, events.TypeNotificationEmailed, msg); err != nil {
		t.Fatalf("publish có queue nhận: %v", err)
	}
	var returned *email.ReturnedError
	if err := pub.Publish(ctx, h.exchange, "type.khong.queue.nao", msg); !errors.As(err, &returned) {
		t.Fatalf("publish không queue nhận = %v; muốn ReturnedError", err)
	}
	// Publisher vẫn dùng được sau một message bị trả lại, và return không lẫn sang lần sau.
	if err := pub.Publish(ctx, h.exchange, events.TypeNotificationEmailed, msg); err != nil {
		t.Fatalf("publish sau khi bị trả: %v", err)
	}
	if err := pub.Publish(ctx, "", h.queue, msg); err != nil {
		t.Fatalf("publish thẳng vào queue (exchange mặc định): %v", err)
	}
}

func TestPublisher_ErrorsWhenNotConnected(t *testing.T) {
	err := email.NewPublisher().Publish(context.Background(), "", "q", amqp.Publishing{})
	if !errors.Is(err, email.ErrNotConnected) {
		t.Fatalf("err = %v; muốn ErrNotConnected", err)
	}
}

// Kết nối đóng rồi Attach kết nối mới: publish lại được (hook OnConnect mở lại sau mỗi lần nối).
func TestPublisher_ReattachAfterConnectionLoss(t *testing.T) {
	h := newHarness(t, 0, nil)
	h.declareTopology()
	pub := email.NewPublisher()
	old, err := amqp.Dial(rabbittest.RabbitURL())
	if err != nil {
		t.Fatal(err)
	}
	if err := pub.Attach(old); err != nil {
		t.Fatal(err)
	}
	_ = old.Close()
	msg := amqp.Publishing{Body: []byte("{}")}
	if err := pub.Publish(context.Background(), "", h.queue, msg); err == nil {
		t.Fatal("publish trên kết nối đã đóng phải lỗi")
	}
	if err := pub.Attach(rabbittest.Dial(t)); err != nil {
		t.Fatal(err)
	}
	if err := pub.Publish(context.Background(), "", h.queue, msg); err != nil {
		t.Fatalf("publish sau Attach: %v", err)
	}
}
