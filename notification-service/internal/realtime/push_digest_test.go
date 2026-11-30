package realtime_test

import (
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/authcontract"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq/rabbittest"
)

// digest.created tới đúng cán bộ trong recipients (mọi tab), chỉ mang total + stale_days (không lộ danh sách hồ sơ /
// email); cán bộ khác và công dân trùng id không nhận.
func TestPush_DigestReachesOnlyRecipientStaff(t *testing.T) {
	r := startRig(t, nil)
	exchange := rabbittest.Name(t, "ex")
	rabbittest.CleanupTopology(t, []string{exchange}, nil)
	startConsumer(t, r.hub, exchange, rabbittest.RabbitURL())
	pub := newPublisher(t, exchange)

	tok5, _ := r.token(t, authcontract.TokenStaff, 5, 0, time.Minute)
	tok6, _ := r.token(t, authcontract.TokenStaff, 6, 0, time.Minute)
	tokCitizen5, _ := r.token(t, authcontract.TokenCitizen, 5, 0, time.Minute)
	tabA, tabB, outsider, citizen5 := r.login(t, tok5), r.login(t, tok5), r.login(t, tok6), r.login(t, tokCitizen5)

	pub.publish(events.TypeDigestCreated, events.DigestCreated{
		RunDate: "2026-11-30", StaleDays: 3, Total: 12, Manager: events.DigestManager{ID: 5, Email: "m@example.com", FullName: "Quản lý"},
		ListURL:    "http://localhost:3000/admin/applications",
		Items:      []events.DigestItem{{Code: "HS-1", URL: "http://x/1"}},
		Recipients: []events.Recipient{{Kind: events.RecipientStaff, ID: 5}},
	})
	for _, c := range []*websocket.Conn{tabA, tabB} {
		msg := readJSON(t, c)
		data, _ := msg["data"].(map[string]any)
		if msg["type"] != "digest.created" || data["total"] != float64(12) || data["stale_days"] != float64(3) || len(data) != 2 {
			t.Fatalf("msg = %v; muốn digest.created chỉ gồm total + stale_days", msg)
		}
	}
	for name, c := range map[string]*websocket.Conn{"cán bộ ngoài recipients": outsider, "công dân cùng id 5": citizen5} {
		if closedWithin(c, 300*time.Millisecond) {
			t.Fatalf("socket %s bị đóng", name)
		}
	}
}

// Payload digest hỏng không làm gateway sập và không tới ai; event hợp lệ sau đó vẫn được đẩy.
func TestPush_MalformedDigestIsDroppedAndGatewayKeepsWorking(t *testing.T) {
	r := startRig(t, nil)
	exchange := rabbittest.Name(t, "ex")
	rabbittest.CleanupTopology(t, []string{exchange}, nil)
	startConsumer(t, r.hub, exchange, rabbittest.RabbitURL())
	pub := newPublisher(t, exchange)
	tok5, _ := r.token(t, authcontract.TokenStaff, 5, 0, time.Minute)
	c := r.login(t, tok5)

	pub.publish(events.TypeDigestCreated, "không phải object")
	pub.publish(events.TypeDigestCreated, events.DigestCreated{StaleDays: 2, Total: 4,
		Recipients: []events.Recipient{{Kind: events.RecipientStaff, ID: 5}}})
	msg := readJSON(t, c)
	data, _ := msg["data"].(map[string]any)
	if msg["type"] != "digest.created" || data["total"] != float64(4) {
		t.Fatalf("msg = %v", msg)
	}
}
