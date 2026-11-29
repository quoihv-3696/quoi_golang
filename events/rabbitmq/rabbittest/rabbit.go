// Package rabbittest là helper test RabbitMQ dùng chung cho các module (API, notification-service, events): URL broker
// test, tên exchange / queue riêng mỗi test, dọn topology và proxy TCP để giả lập mạng hỏng / broker treo.
package rabbittest

import (
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"testing"

	amqp "github.com/rabbitmq/amqp091-go"
)

const defaultTestRabbitURL = "amqp://psms:psms@localhost:5673/"

// RabbitURL là RabbitMQ test (TEST_RABBITMQ_URL, mặc định RabbitMQ của docker-compose).
func RabbitURL() string {
	if u := os.Getenv("TEST_RABBITMQ_URL"); u != "" {
		return u
	}
	return defaultTestRabbitURL
}

// Dial nối thẳng RabbitMQ test và đóng khi test xong.
func Dial(t *testing.T) *amqp.Connection {
	t.Helper()
	conn, err := amqp.Dial(RabbitURL())
	if err != nil {
		t.Fatalf("nối RabbitMQ test: %v (đã chạy `make up` chưa?)", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// Name trả tên exchange / queue riêng cho một test: broker dùng chung giữa các test chạy song song.
func Name(t *testing.T, kind string) string {
	t.Helper()
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return "test." + kind + "." + hex.EncodeToString(b)
}

// CleanupTopology xóa queue và exchange của test khi test xong (qua kết nối riêng, kết nối của test có thể đã đóng).
func CleanupTopology(t *testing.T, exchanges, queues []string) {
	t.Helper()
	t.Cleanup(func() {
		conn, err := amqp.Dial(RabbitURL())
		if err != nil {
			t.Logf("dọn topology: %v", err)
			return
		}
		defer func() { _ = conn.Close() }()
		ch, err := conn.Channel()
		if err != nil {
			t.Logf("dọn topology: %v", err)
			return
		}
		for _, q := range queues {
			_, _ = ch.QueueDelete(q, false, false, false)
		}
		for _, e := range exchanges {
			_ = ch.ExchangeDelete(e, false, false)
		}
	})
}

// BrokerAddr là host:port của RabbitMQ test (đích của Proxy).
func BrokerAddr(t *testing.T) string {
	t.Helper()
	u, err := url.Parse(RabbitURL())
	if err != nil {
		t.Fatal(err)
	}
	return u.Host
}

// ViaProxy trả URL RabbitMQ test đi qua proxy ở addr (giữ user, mật khẩu, vhost).
func ViaProxy(t *testing.T, addr string) string {
	t.Helper()
	u, err := url.Parse(RabbitURL())
	if err != nil {
		t.Fatal(err)
	}
	u.Host = addr
	return u.String()
}
