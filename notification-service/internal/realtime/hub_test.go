package realtime

import (
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func mustRegister(t *testing.T, h *Hub, key string, pwv int64) *client {
	t.Helper()
	c := newClient(key, pwv)
	if err := h.register(c); err != nil {
		t.Fatal(err)
	}
	return c
}

func recv(c *client) (string, bool) {
	select {
	case m := <-c.send:
		return string(m), true
	default:
		return "", false
	}
}

func closed(c *client) bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

func TestHub_SendToOnlyTargetAccount(t *testing.T) {
	h := NewHub()
	a1, a2 := mustRegister(t, h, "citizen:45", 0), mustRegister(t, h, "citizen:45", 0)
	b := mustRegister(t, h, "citizen:46", 0)
	staff := mustRegister(t, h, "staff:45", 0) // cùng id khác loại: khác tài khoản
	h.SendTo("citizen:45", []byte("x"))
	for _, c := range []*client{a1, a2} {
		if m, ok := recv(c); !ok || m != "x" {
			t.Fatalf("socket của citizen:45 không nhận: %q %v", m, ok)
		}
	}
	for _, c := range []*client{b, staff} {
		if m, ok := recv(c); ok {
			t.Fatalf("socket tài khoản khác nhận %q", m)
		}
	}
	h.SendTo("citizen:999", []byte("không ai")) // không panic
}

func TestHub_Broadcast(t *testing.T) {
	h := NewHub()
	a, b := mustRegister(t, h, "citizen:1", 0), mustRegister(t, h, "staff:2", 0)
	h.Broadcast([]byte("resync"))
	for _, c := range []*client{a, b} {
		if m, ok := recv(c); !ok || m != "resync" {
			t.Fatalf("nhận %q %v", m, ok)
		}
	}
}

func TestHub_PerAccountCap(t *testing.T) {
	h := NewHub()
	for range maxPerAccount {
		mustRegister(t, h, "citizen:45", 0)
	}
	if err := h.register(newClient("citizen:45", 0)); !errors.Is(err, errTooManyConnections) {
		t.Fatalf("err = %v; muốn errTooManyConnections", err)
	}
	if err := h.register(newClient("citizen:46", 0)); err != nil {
		t.Fatalf("tài khoản khác bị chặn: %v", err)
	}
	if h.Count() != maxPerAccount+1 {
		t.Fatalf("Count = %d", h.Count())
	}
}

// Client chậm (hàng đợi đầy) bị gỡ + đóng 1013; client khác vẫn nhận.
func TestHub_SlowClientRemoved(t *testing.T) {
	h := NewHub()
	slow, fast := mustRegister(t, h, "citizen:1", 0), mustRegister(t, h, "citizen:1", 0)
	for range sendBuffer {
		h.SendTo("citizen:1", []byte("m"))
		recv(fast) // fast đọc kịp
	}
	h.SendTo("citizen:1", []byte("tràn"))
	if !closed(slow) || slow.code != websocket.StatusTryAgainLater {
		t.Fatalf("client chậm: closed=%v code=%d", closed(slow), slow.code)
	}
	if closed(fast) {
		t.Fatal("client nhanh bị đóng")
	}
	if m, ok := recv(fast); !ok || m != "tràn" {
		t.Fatalf("client nhanh nhận %q %v", m, ok)
	}
	if h.Count() != 1 {
		t.Fatalf("Count = %d; muốn 1", h.Count())
	}
}

// G2: chỉ đóng socket có pwv < mốc; token mới hơn mốc (đăng nhập lại sau khi thu hồi) được giữ.
func TestHub_CloseAccountOnlyOlderPWV(t *testing.T) {
	h := NewHub()
	old1, old2 := mustRegister(t, h, "staff:12", 100), mustRegister(t, h, "staff:12", 199)
	atCutoff, newer := mustRegister(t, h, "staff:12", 200), mustRegister(t, h, "staff:12", 300)
	other := mustRegister(t, h, "staff:13", 0)
	h.CloseAccount("staff:12", 200)
	for _, c := range []*client{old1, old2} {
		if !closed(c) || c.code != StatusSessionRevoked {
			t.Fatalf("pwv %d: closed=%v code=%d; muốn 4003", c.pwv, closed(c), c.code)
		}
	}
	for _, c := range []*client{atCutoff, newer, other} {
		if closed(c) {
			t.Fatalf("pwv %d bị đóng", c.pwv)
		}
	}
	if h.Count() != 3 {
		t.Fatalf("Count = %d; muốn 3", h.Count())
	}
}

func TestHub_CloseAllWaitsForHandlers(t *testing.T) {
	h := NewHub()
	a, b := mustRegister(t, h, "citizen:1", 0), mustRegister(t, h, "staff:1", 0)
	finished := make(chan struct{})
	go func() { // giả handler: thấy yêu cầu đóng thì gỡ socket
		<-a.done
		h.unregister(a)
		<-b.done
		time.Sleep(50 * time.Millisecond)
		h.unregister(b)
		close(finished)
	}()
	h.CloseAll(websocket.StatusGoingAway, 2*time.Second)
	select {
	case <-finished:
	default:
		t.Fatal("CloseAll trả về trước khi handler xong")
	}
	if a.code != websocket.StatusGoingAway || b.code != websocket.StatusGoingAway {
		t.Fatalf("codes = %d, %d", a.code, b.code)
	}
	if err := h.register(newClient("citizen:2", 0)); !errors.Is(err, errHubClosing) {
		t.Fatalf("err = %v; muốn errHubClosing", err)
	}
}

func TestHub_CloseAllTimesOut(t *testing.T) {
	h := NewHub()
	mustRegister(t, h, "citizen:1", 0) // handler không bao giờ xong
	start := time.Now()
	h.CloseAll(websocket.StatusGoingAway, 100*time.Millisecond)
	if d := time.Since(start); d > time.Second {
		t.Fatalf("CloseAll chờ %v", d)
	}
}

// Nhiều goroutine đăng ký / gửi / thu hồi / gỡ đồng thời (chạy với -race); Count về 0 khi mọi client đã gỡ.
func TestHub_ConcurrentCountReturnsToZero(t *testing.T) {
	h := NewHub()
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			key := "citizen:" + strconv.Itoa(i%4)
			c := newClient(key, int64(i))
			if h.register(c) != nil {
				return // đủ 10 socket của tài khoản này
			}
			for range 20 {
				h.SendTo(key, []byte("x"))
				select {
				case <-c.send:
				default:
				}
			}
			h.Broadcast([]byte("r"))
			h.CloseAccount(key, int64(i))
			h.Count()
			h.unregister(c)
			h.unregister(c) // gọi lại không làm Count / wg lệch
		}()
	}
	wg.Wait()
	if n := h.Count(); n != 0 {
		t.Fatalf("Count = %d; muốn 0", n)
	}
	h.CloseAll(websocket.StatusGoingAway, time.Second) // wg về 0 nên không chờ
}
