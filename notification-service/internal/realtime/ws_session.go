package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/coder/websocket"

	"github.com/awesome-academy/quoi_golang/events/authcontract"
)

// session chạy phiên đã xác thực của một socket tới khi nó đóng: gửi auth_ok, đăng ký Hub, rồi vòng ghi (message từ Hub,
// hết hạn token → 4001, yêu cầu đóng từ Hub). Goroutine đọc chỉ để nhận pong / close; client gửi gì cũng bị đóng 1008.
func (g *Gateway) session(ctx context.Context, conn *websocket.Conn, claims *authcontract.Claims) {
	id, _ := claims.AccountID() // Verify đã kiểm sub
	c := newClient(AccountKey(string(claims.Type), int64(id)), claims.PasswordVersion)
	exp := claims.ExpiresAt.Time
	authOK, err := json.Marshal(struct {
		Type      string `json:"type"`
		ExpiresAt string `json:"expires_at"`
	}{"auth_ok", exp.UTC().Format(time.RFC3339)})
	if err != nil {
		_ = conn.Close(websocket.StatusInternalError, "lỗi nội bộ")
		return
	}
	c.send <- authOK // vào hàng đợi TRƯỚC khi Register: không event nào chen trước auth_ok
	if err := g.o.Hub.register(c); err != nil {
		code, reason := websocket.StatusTryAgainLater, "quá nhiều kết nối của tài khoản"
		if errors.Is(err, errHubClosing) {
			code, reason = websocket.StatusGoingAway, "server đang tắt"
		}
		_ = conn.Close(code, reason)
		return
	}
	defer g.o.Hub.unregister(c)

	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		if _, _, err := conn.Read(ctx); err == nil {
			c.close(websocket.StatusPolicyViolation, "client không được gửi message sau auth")
		}
	}()
	pingCtx, stopPing := context.WithCancel(ctx)
	defer func() { stopPing(); _ = conn.CloseNow(); <-readDone }()
	go g.pingLoop(pingCtx, conn)

	expTimer := time.NewTimer(time.Until(exp))
	defer expTimer.Stop()
	for {
		select {
		case msg := <-c.send:
			wctx, cancel := context.WithTimeout(ctx, g.o.WriteTimeout)
			err := conn.Write(wctx, websocket.MessageText, msg)
			cancel()
			if err != nil {
				return
			}
		case <-expTimer.C:
			c.close(StatusTokenExpired, "token hết hạn")
		case <-c.done:
			_ = conn.Close(c.code, c.reason)
			return
		case <-readDone:
			select { // đọc xong vì client gửi message sau auth: c.done đã đóng trước readDone
			case <-c.done:
				_ = conn.Close(c.code, c.reason)
			default:
			}
			return
		}
	}
}

// pingLoop ping định kỳ; không có pong trong PongTimeout thì ngắt kết nối (goroutine đọc nhận pong và trả lỗi khi ngắt).
func (g *Gateway) pingLoop(ctx context.Context, conn *websocket.Conn) {
	t := time.NewTicker(g.o.PingInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			pctx, cancel := context.WithTimeout(ctx, g.o.PongTimeout)
			err := conn.Ping(pctx)
			cancel()
			if err != nil {
				if ctx.Err() == nil {
					slog.DebugContext(ctx, "ws: không nhận pong, ngắt kết nối", slog.Any("error", err))
					_ = conn.CloseNow()
				}
				return
			}
		}
	}
}
