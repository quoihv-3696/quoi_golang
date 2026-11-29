package realtime

import (
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// maxPerAccount là số socket đã xác thực tối đa của một tài khoản (mỗi tab một socket).
const maxPerAccount = 10

var (
	errTooManyConnections = errors.New("tài khoản vượt giới hạn số kết nối")
	errHubClosing         = errors.New("hub đang đóng")
)

// AccountKey là khóa Hub của một tài khoản: kind "citizen" hoặc "staff" (hai bảng đánh id riêng nên phải kèm loại).
func AccountKey(kind string, id int64) string { return kind + ":" + strconv.FormatInt(id, 10) }

// Hub giữ các socket đã xác thực theo tài khoản và đẩy message tới chúng. An toàn khi gọi đồng thời.
type Hub struct {
	mu      sync.RWMutex
	byKey   map[string]map[*client]struct{}
	n       int
	closing bool
	wg      sync.WaitGroup // mỗi client đã Register tới khi handler của nó thoát
}

func NewHub() *Hub { return &Hub{byKey: map[string]map[*client]struct{}{}} }

// Count là số socket đã xác thực đang giữ (chưa tính socket đang chờ auth).
func (h *Hub) Count() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.n
}

// register thêm c vào hub. Lỗi khi tài khoản đã đủ maxPerAccount socket hoặc hub đang đóng.
func (h *Hub) register(c *client) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closing {
		return errHubClosing
	}
	if len(h.byKey[c.key]) >= maxPerAccount {
		return fmt.Errorf("%w: %s", errTooManyConnections, c.key)
	}
	set := h.byKey[c.key]
	if set == nil {
		set = map[*client]struct{}{}
		h.byKey[c.key] = set
	}
	set[c] = struct{}{}
	h.n++
	h.wg.Add(1)
	return nil
}

// unregister gỡ c khỏi hub và báo handler của nó đã xong (CloseAll chờ việc này). An toàn khi gọi nhiều lần.
func (h *Hub) unregister(c *client) {
	h.remove(c)
	c.released.Do(h.wg.Done)
}

// remove gỡ c khỏi bảng tra (idempotent) nhưng chưa báo handler xong.
func (h *Hub) remove(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if set, ok := h.byKey[c.key]; ok {
		if _, in := set[c]; in {
			delete(set, c)
			h.n--
			if len(set) == 0 {
				delete(h.byKey, c.key)
			}
		}
	}
}

// SendTo gửi msg tới mọi socket của key. Socket có hàng đợi đầy (client chậm) bị gỡ và đóng 1013 thay vì làm nghẽn Hub.
func (h *Hub) SendTo(key string, msg []byte) {
	h.mu.RLock()
	var slow []*client
	for c := range h.byKey[key] {
		if !c.trySend(msg) {
			slow = append(slow, c)
		}
	}
	h.mu.RUnlock()
	h.dropSlow(slow)
}

// Broadcast gửi msg tới mọi socket (vd. resync sau khi mất kết nối RabbitMQ).
func (h *Hub) Broadcast(msg []byte) {
	h.mu.RLock()
	var slow []*client
	for _, set := range h.byKey {
		for c := range set {
			if !c.trySend(msg) {
				slow = append(slow, c)
			}
		}
	}
	h.mu.RUnlock()
	h.dropSlow(slow)
}

func (h *Hub) dropSlow(slow []*client) {
	for _, c := range slow {
		h.remove(c)
		c.close(websocket.StatusTryAgainLater, "client quá chậm")
	}
}

// CloseAccount đóng (mã 4003) các socket của key có pwv nhỏ hơn cutoffPWV; socket mang token mới hơn mốc (đăng nhập sau
// khi thu hồi) được giữ.
func (h *Hub) CloseAccount(key string, cutoffPWV int64) {
	h.mu.Lock()
	var stale []*client
	for c := range h.byKey[key] {
		if c.pwv < cutoffPWV {
			stale = append(stale, c)
		}
	}
	h.mu.Unlock()
	for _, c := range stale {
		h.remove(c)
		c.close(StatusSessionRevoked, "phiên bị thu hồi")
	}
}

// CloseAll đóng mọi socket với code (tắt server: socket đã hijack không được http.Server.Shutdown đóng), không nhận
// socket mới, rồi chờ tối đa wait để các handler gửi xong khung đóng.
func (h *Hub) CloseAll(code websocket.StatusCode, wait time.Duration) {
	h.mu.Lock()
	h.closing = true
	var all []*client
	for _, set := range h.byKey {
		for c := range set {
			all = append(all, c)
		}
	}
	h.mu.Unlock()
	for _, c := range all {
		c.close(code, "server đang tắt")
	}
	done := make(chan struct{})
	go func() { h.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(wait):
	}
}
