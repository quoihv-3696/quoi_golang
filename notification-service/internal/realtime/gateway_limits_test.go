package realtime_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/go-redis/redis_rate/v10"

	"github.com/awesome-academy/quoi_golang/events/authcontract"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/realtime"
)

// Origin sai bị 403 ngay lúc upgrade (trước Accept), kể cả cùng host khác cổng và thiếu Origin; origin khớp đủ thì qua.
func TestGateway_OriginCheck(t *testing.T) {
	r := startRig(t, func(o *realtime.Options) { o.AllowedOrigins = []string{testOrigin, "https://app.example.gov.vn"} })
	for _, bad := range []string{"https://evil.example", "http://localhost:3001", "https://localhost:3000", "http://localhost", "null", ""} {
		conn, status, err := r.tryDial(bad)
		if err == nil {
			_ = conn.CloseNow()
			t.Fatalf("Origin %q được nhận; muốn 403", bad)
		}
		if status != http.StatusForbidden {
			t.Fatalf("Origin %q: HTTP %d (%v); muốn 403", bad, status, err)
		}
	}
	for _, good := range []string{testOrigin, "https://app.example.gov.vn", "HTTPS://APP.example.gov.vn:443"} {
		conn, status, err := r.tryDial(good)
		if err != nil {
			t.Fatalf("Origin %q: HTTP %d (%v); muốn nâng cấp được", good, status, err)
		}
		_ = conn.CloseNow()
	}
}

// Socket chưa auth thứ 21 của một IP bị accept rồi đóng 1013; chỗ được trả lại khi socket đóng.
func TestGateway_UnauthPerIPCap1013(t *testing.T) {
	r := startRig(t, func(o *realtime.Options) { o.AuthTimeout = time.Minute })
	var first *websocket.Conn
	for i := range 20 {
		c := r.dial(t, testOrigin)
		if i == 0 {
			first = c
		}
	}
	expectClose(t, r.dial(t, testOrigin), websocket.StatusTryAgainLater)

	_ = first.CloseNow()
	eventually(t, "chỗ được trả lại", func() bool {
		c, _, err := r.tryDial(testOrigin)
		if err != nil {
			return false
		}
		defer func() { _ = c.CloseNow() }()
		// còn chỗ thì socket giữ nguyên (không bị đóng 1013): đọc ngắn không ra close.
		return !closedWithin(c, 200*time.Millisecond)
	})
}

func TestGateway_UnauthInstanceCap1013(t *testing.T) {
	r := startRig(t, func(o *realtime.Options) { o.AuthTimeout = time.Minute; o.MaxUnauth = 3 })
	for range 3 {
		r.dial(t, testOrigin)
	}
	expectClose(t, r.dial(t, testOrigin), websocket.StatusTryAgainLater)
}

// Upgrade vượt bucket (burst 2) bị 429 trước Accept.
func TestGateway_UpgradeRateLimit429(t *testing.T) {
	r := startRig(t, func(o *realtime.Options) {
		o.UpgradeLimit = redis_rate.Limit{Rate: 1, Burst: 2, Period: time.Minute}
	})
	for range 2 {
		conn, _, err := r.tryDial(testOrigin)
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.CloseNow()
	}
	if conn, status, err := r.tryDial(testOrigin); err == nil || status != http.StatusTooManyRequests {
		if conn != nil {
			_ = conn.CloseNow()
		}
		t.Fatalf("upgrade thứ 3: HTTP %d (%v); muốn 429", status, err)
	}
}

// Client không trả pong (không đọc) bị ngắt sau PongTimeout và Hub gỡ socket.
func TestGateway_PongTimeoutDropsClient(t *testing.T) {
	r := startRig(t, func(o *realtime.Options) {
		o.PingInterval = 100 * time.Millisecond
		o.PongTimeout = 200 * time.Millisecond
	})
	tok, _ := r.token(t, authcontract.TokenCitizen, 45, 0, time.Minute)
	conn := r.dial(t, testOrigin)
	sendAuth(t, conn, tok) // rồi không Read nữa: thư viện chỉ trả pong khi client đang đọc
	eventually(t, "hub có socket", func() bool { return r.hub.Count() == 1 })
	eventually(t, "socket không pong bị gỡ", func() bool { return r.hub.Count() == 0 })
}

// Tắt server: CloseAll đóng socket 1001 và chờ handler xong.
func TestGateway_CloseAllGoingAway1001(t *testing.T) {
	r := startRig(t, nil)
	tok, _ := r.token(t, authcontract.TokenCitizen, 45, 0, time.Minute)
	conn := r.login(t, tok)
	done := make(chan struct{})
	go func() { r.hub.CloseAll(websocket.StatusGoingAway, 3*time.Second); close(done) }()
	expectClose(t, conn, websocket.StatusGoingAway)
	<-done // CloseAll trả về khi handler đã gỡ socket (không phải chờ hết hạn)
	if n := r.hub.Count(); n != 0 {
		t.Fatalf("Count = %d; muốn 0", n)
	}
	// Sau CloseAll không nhận socket mới.
	late, _ := r.token(t, authcontract.TokenCitizen, 46, 0, time.Minute)
	c2 := r.dial(t, testOrigin)
	sendAuth(t, c2, late)
	expectClose(t, c2, websocket.StatusGoingAway)
}
