package realtime_test

import (
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/authcontract"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq/rabbittest"
)

// chat.message.created tới đúng các cán bộ trong recipients (mọi tab), chỉ mang thread_id + message_id; cán bộ khác và
// công dân trùng id không nhận.
func TestPush_ChatMessageReachesOnlyRecipientStaff(t *testing.T) {
	r := startRig(t, nil)
	exchange := rabbittest.Name(t, "ex")
	rabbittest.CleanupTopology(t, []string{exchange}, nil)
	startConsumer(t, r.hub, exchange, rabbittest.RabbitURL())
	pub := newPublisher(t, exchange)

	tok3, _ := r.token(t, authcontract.TokenStaff, 3, 0, time.Minute)
	tok12, _ := r.token(t, authcontract.TokenStaff, 12, 0, time.Minute)
	tok13, _ := r.token(t, authcontract.TokenStaff, 13, 0, time.Minute)
	tokCitizen3, _ := r.token(t, authcontract.TokenCitizen, 3, 0, time.Minute)
	sender, receiverA, receiverB := r.login(t, tok3), r.login(t, tok12), r.login(t, tok12)
	outsider, citizen3 := r.login(t, tok13), r.login(t, tokCitizen3)

	app := int64(9)
	pub.publish(events.TypeChatMessageCreated, events.ChatMessageCreated{ThreadID: 7, MessageID: 991, SenderID: 3,
		Kind: events.ChatThreadApplication, ApplicationID: &app,
		Recipients: []events.Recipient{{Kind: events.RecipientStaff, ID: 3}, {Kind: events.RecipientStaff, ID: 12}}})
	for _, c := range []*websocket.Conn{sender, receiverA, receiverB} {
		msg := readJSON(t, c)
		data, _ := msg["data"].(map[string]any)
		if msg["type"] != "chat.message.created" || data["thread_id"] != float64(7) || data["message_id"] != float64(991) || len(data) != 2 {
			t.Fatalf("msg = %v; muốn chat.message.created chỉ gồm thread_id + message_id", msg)
		}
	}
	for name, c := range map[string]*websocket.Conn{"cán bộ ngoài recipients": outsider, "công dân cùng id 3": citizen3} {
		if closedWithin(c, 300*time.Millisecond) {
			t.Fatalf("socket %s bị đóng", name)
		}
	}
}
