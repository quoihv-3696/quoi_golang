package realtime

import (
	"sync"

	"github.com/coder/websocket"
)

// Mã đóng riêng của ứng dụng (khoảng 4000-4999).
const (
	StatusTokenExpired   websocket.StatusCode = 4001 // token hết hạn: client lấy token mới rồi nối lại
	StatusSessionRevoked websocket.StatusCode = 4003 // phiên bị thu hồi (khóa tài khoản, đổi mật khẩu)
)

const sendBuffer = 32

// client là một socket đã xác thực trong Hub, tách khỏi kết nối thật để Hub test được thuần bộ nhớ. send là hàng đợi
// ghi (đầy = client chậm); done đóng khi có yêu cầu đóng, code / reason là lý do (ghi trước khi đóng done).
type client struct {
	key  string // "citizen:<id>" hoặc "staff:<id>"
	pwv  int64  // pwv của token: CloseAccount chỉ đóng token cũ hơn mốc thu hồi
	send chan []byte
	done chan struct{}

	once   sync.Once
	code   websocket.StatusCode
	reason string

	released sync.Once // Hub.wg.Done đúng một lần
}

func newClient(key string, pwv int64) *client {
	return &client{key: key, pwv: pwv, send: make(chan []byte, sendBuffer), done: make(chan struct{})}
}

// close yêu cầu đóng với code / reason; gọi lại không đổi lý do đầu tiên. Không chặn: vòng ghi của handler thực hiện đóng.
func (c *client) close(code websocket.StatusCode, reason string) {
	c.once.Do(func() {
		c.code, c.reason = code, reason
		close(c.done)
	})
}

// trySend xếp msg vào hàng đợi ghi; false khi đầy (client chậm).
func (c *client) trySend(msg []byte) bool {
	select {
	case c.send <- msg:
		return true
	default:
		return false
	}
}
