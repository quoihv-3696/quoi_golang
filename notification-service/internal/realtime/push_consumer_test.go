package realtime_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/coder/websocket"
	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/authcontract"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq/rabbittest"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/realtime"
)

// startConsumer gắn PushConsumer của hub vào một broker thật (exchange riêng của test) và chờ consumer dựng xong.
func startConsumer(t *testing.T, hub *realtime.Hub, exchange, url string) *realtime.PushConsumer {
	t.Helper()
	broker := rabbitmq.New(url, rabbittest.Name(t, "conn"))
	pc := realtime.NewPushConsumer(hub, exchange)
	pc.Attach(broker)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); broker.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	eventually(t, "consumer push dựng xong", func() bool { return pc.Connects() >= 1 })
	return pc
}

// publisher publish envelope tới exchange test (khai báo y như bên relay).
type publisher struct {
	t        *testing.T
	ch       *amqp.Channel
	exchange string
}

func newPublisher(t *testing.T, exchange string) *publisher {
	t.Helper()
	ch, err := rabbittest.Dial(t).Channel()
	if err != nil {
		t.Fatal(err)
	}
	if err := ch.ExchangeDeclare(exchange, events.ExchangeKind, true, false, false, false, nil); err != nil {
		t.Fatal(err)
	}
	return &publisher{t: t, ch: ch, exchange: exchange}
}

func (p *publisher) publish(typ string, payload any) {
	p.t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		p.t.Fatal(err)
	}
	env, err := json.Marshal(events.Envelope{ID: randHex(p.t), Type: typ, Version: 1, OccurredAt: time.Now(), Payload: body})
	if err != nil {
		p.t.Fatal(err)
	}
	if err := p.ch.PublishWithContext(p.t.Context(), p.exchange, typ, false, false,
		amqp.Publishing{ContentType: "application/json", Body: env}); err != nil {
		p.t.Fatal(err)
	}
}

func notification(id, appID int64, recipients ...events.Recipient) events.NotificationCreated {
	return events.NotificationCreated{NotificationID: id, CitizenID: 45, Title: "không được lộ ra socket", Body: "bí mật",
		Application: events.ApplicationRef{ID: appID, Code: "HS-1"}, Recipients: recipients}
}

func citizen(id int64) events.Recipient {
	return events.Recipient{Kind: events.RecipientCitizen, ID: id}
}

func TestPush_NotificationReachesOnlyRecipientCitizen(t *testing.T) {
	r := startRig(t, nil)
	exchange := rabbittest.Name(t, "ex")
	rabbittest.CleanupTopology(t, []string{exchange}, nil)
	startConsumer(t, r.hub, exchange, rabbittest.RabbitURL())
	pub := newPublisher(t, exchange)

	tok45, _ := r.token(t, authcontract.TokenCitizen, 45, 0, time.Minute)
	tok46, _ := r.token(t, authcontract.TokenCitizen, 46, 0, time.Minute)
	tabA, tabB, other := r.login(t, tok45), r.login(t, tok45), r.login(t, tok46)

	pub.publish(events.TypeNotificationCreated, notification(123, 9, citizen(45)))
	for _, c := range []*websocket.Conn{tabA, tabB} {
		msg := readJSON(t, c)
		data, _ := msg["data"].(map[string]any)
		if msg["type"] != "notification.created" || data["notification_id"] != float64(123) || data["application_id"] != float64(9) || len(data) != 2 {
			t.Fatalf("msg = %v; muốn notification.created chỉ gồm 2 id", msg)
		}
	}
	// citizen 46 không nhận gì (đọc có hạn: hết hạn thì thư viện đóng conn, đây là bước cuối của conn này).
	if closedWithin(other, 300*time.Millisecond) {
		t.Fatal("socket của citizen 46 bị đóng")
	}
}

// Người nhận là staff không nhận notification.created (chỉ công dân có chuông); event type lạ và payload hỏng bị bỏ qua
// mà consumer vẫn chạy tiếp.
func TestPush_IgnoresStaffUnknownAndMalformed(t *testing.T) {
	r := startRig(t, nil)
	exchange := rabbittest.Name(t, "ex")
	rabbittest.CleanupTopology(t, []string{exchange}, nil)
	startConsumer(t, r.hub, exchange, rabbittest.RabbitURL())
	pub := newPublisher(t, exchange)
	tok, _ := r.token(t, authcontract.TokenCitizen, 45, 0, time.Minute)
	conn := r.login(t, tok)

	pub.publish(events.TypeNotificationCreated, notification(1, 1, events.Recipient{Kind: events.RecipientStaff, ID: 45}))
	pub.publish(events.TypeNotificationCreated, "không phải object") // payload hỏng
	pub.publish(events.TypeAccountSessionsRevoked, map[string]any{"account_type": "alien", "account_id": 45})
	if err := pub.ch.PublishWithContext(t.Context(), exchange, events.TypeNotificationCreated, false, false,
		amqp.Publishing{Body: []byte("{không phải envelope")}); err != nil {
		t.Fatal(err)
	}
	pub.publish(events.TypeNotificationCreated, notification(2, 7, citizen(45)))
	msg := readJSON(t, conn)
	if data, _ := msg["data"].(map[string]any); data["notification_id"] != float64(2) {
		t.Fatalf("msg đầu tiên = %v; muốn notification 2 (các event kia bị bỏ qua)", msg)
	}
}

// Mỗi instance gateway có queue riêng: hai Hub (hai consumer) cùng nhận một event.
func TestPush_TwoHubsBothDeliver(t *testing.T) {
	r1, r2 := startRig(t, nil), startRig(t, nil)
	exchange := rabbittest.Name(t, "ex")
	rabbittest.CleanupTopology(t, []string{exchange}, nil)
	startConsumer(t, r1.hub, exchange, rabbittest.RabbitURL())
	startConsumer(t, r2.hub, exchange, rabbittest.RabbitURL())
	pub := newPublisher(t, exchange)

	tok1, _ := r1.token(t, authcontract.TokenCitizen, 45, 0, time.Minute)
	tok2, _ := r2.token(t, authcontract.TokenCitizen, 45, 0, time.Minute)
	c1, c2 := r1.login(t, tok1), r2.login(t, tok2)
	pub.publish(events.TypeNotificationCreated, notification(5, 3, citizen(45)))
	for i, c := range []*websocket.Conn{c1, c2} {
		if msg := readJSON(t, c); msg["type"] != "notification.created" {
			t.Fatalf("hub %d nhận %v", i+1, msg)
		}
	}
}

// account.sessions_revoked: chỉ socket có pwv < cutoff bị đóng 4003, socket token mới hơn mốc giữ nguyên (G2).
func TestPush_SessionsRevokedClosesOnlyOlderPWV(t *testing.T) {
	r := startRig(t, nil)
	exchange := rabbittest.Name(t, "ex")
	rabbittest.CleanupTopology(t, []string{exchange}, nil)
	startConsumer(t, r.hub, exchange, rabbittest.RabbitURL())
	pub := newPublisher(t, exchange)

	oldTok, _ := r.token(t, authcontract.TokenStaff, 12, 100, time.Minute)
	newTok, _ := r.token(t, authcontract.TokenStaff, 12, 300, time.Minute)
	otherTok, _ := r.token(t, authcontract.TokenStaff, 13, 100, time.Minute)
	oldConn, newConn, otherConn := r.login(t, oldTok), r.login(t, newTok), r.login(t, otherTok)

	pub.publish(events.TypeAccountSessionsRevoked, events.AccountSessionsRevoked{
		AccountType: "staff", AccountID: 12, CutoffPWV: 200, Recipients: []events.Recipient{{Kind: events.RecipientStaff, ID: 12}}})
	expectClose(t, oldConn, realtime.StatusSessionRevoked)
	eventually(t, "chỉ còn 2 socket", func() bool { return r.hub.Count() == 2 })

	// Hai socket còn lại vẫn sống: tắt server thì nhận 1001, không phải 4003.
	go r.hub.CloseAll(websocket.StatusGoingAway, 3*time.Second)
	expectClose(t, newConn, websocket.StatusGoingAway)
	expectClose(t, otherConn, websocket.StatusGoingAway)
}

// Mất kết nối RabbitMQ rồi nối lại: consumer dựng lại queue và mọi client nhận resync (event có thể đã lỡ); event sau đó
// lại tới bình thường. Không có resync ở lần nối đầu.
func TestPush_ReconnectSendsResync(t *testing.T) {
	r := startRig(t, nil)
	exchange := rabbittest.Name(t, "ex")
	rabbittest.CleanupTopology(t, []string{exchange}, nil)
	proxy := rabbittest.NewProxy(t, rabbittest.BrokerAddr(t))
	pc := startConsumer(t, r.hub, exchange, rabbittest.ViaProxy(t, proxy.Addr()))
	pub := newPublisher(t, exchange)
	tok, _ := r.token(t, authcontract.TokenCitizen, 45, 0, time.Minute)
	conn := r.login(t, tok)

	pub.publish(events.TypeNotificationCreated, notification(1, 1, citizen(45)))
	if msg := readJSON(t, conn); msg["type"] != "notification.created" {
		t.Fatalf("lần nối đầu nhận %v; muốn notification.created (không resync)", msg)
	}

	proxy.DropAll()
	eventually(t, "consumer dựng lại sau khi nối lại", func() bool { return pc.Connects() >= 2 })
	if msg := readJSON(t, conn); msg["type"] != "resync" {
		t.Fatalf("sau khi nối lại nhận %v; muốn resync", msg)
	}
	pub.publish(events.TypeNotificationCreated, notification(2, 2, citizen(45)))
	if msg := readJSON(t, conn); msg["type"] != "notification.created" {
		t.Fatalf("sau resync nhận %v", msg)
	}

	_ = conn.Close(websocket.StatusNormalClosure, "")
	eventually(t, "hub về 0", func() bool { return r.hub.Count() == 0 })
}
