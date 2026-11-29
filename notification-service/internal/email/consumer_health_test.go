package email_test

import (
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq/rabbittest"
)

func TestConsumer_DLQDepthAndTopologyOK(t *testing.T) {
	h := newHarness(t, 0, nil)
	h.start()
	for range 2 {
		h.publishRaw(h.exchange, "notification.created", []byte("{hỏng"))
	}
	eventually(t, 10*time.Second, "DLQ có 2 message", func() bool {
		depth, ok := h.consumer.DLQDepth()
		return ok && depth == 2
	})
	if !h.consumer.TopologyOK() {
		t.Fatal("topology phải ok")
	}
}

// Retry queue đã tồn tại với args khác: broker từ chối khai báo → TopologyOK = false (/health báo "error").
func TestConsumer_TopologyMismatchReported(t *testing.T) {
	h := newHarness(t, 0, nil)
	ch, err := rabbittest.Dial(t).Channel()
	if err != nil {
		t.Fatal(err)
	}
	retry := rabbitmq.RetryQueueName(h.queue, testDelays[0])
	if _, err := ch.QueueDeclare(retry, true, false, false, false, amqp.Table{"x-message-ttl": int64(999999)}); err != nil {
		t.Fatal(err)
	}
	h.noDeclare = true
	h.start()
	eventually(t, 10*time.Second, "topology báo lỗi", func() bool { return !h.consumer.TopologyOK() })
}
