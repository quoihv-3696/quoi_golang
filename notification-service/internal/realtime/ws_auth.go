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

type authMessage struct {
	Type  string `json:"type"`
	Token string `json:"token"`
}

// authenticate chờ message auth đầu tiên trong AuthTimeout rồi kiểm token. ok = false: đã đóng conn với mã phù hợp (1008
// auth thiếu / sai / thu hồi, 1011 lỗi Redis) hoặc client đã tự ngắt. Không bao giờ log token.
func (g *Gateway) authenticate(ctx context.Context, conn *websocket.Conn) (*authcontract.Claims, bool) {
	// Hết giờ thì tự đóng 1008: Read treo trên ctx không hạn nên không phụ thuộc cách thư viện xử lý ctx hết hạn.
	timer := time.AfterFunc(g.o.AuthTimeout, func() { _ = conn.Close(websocket.StatusPolicyViolation, "hết hạn chờ auth") })
	_, data, err := conn.Read(ctx)
	if !timer.Stop() || err != nil {
		return nil, false // hết giờ (timer đã đóng conn) hoặc client ngắt / vượt read limit
	}
	var msg authMessage
	if err := json.Unmarshal(data, &msg); err != nil || msg.Type != "auth" || msg.Token == "" {
		_ = conn.Close(websocket.StatusPolicyViolation, "message auth không hợp lệ")
		return nil, false
	}
	vctx, cancel := context.WithTimeout(ctx, verifyTimeout)
	defer cancel()
	claims, err := g.o.Verifier.Verify(vctx, msg.Token)
	switch {
	case err == nil:
		return claims, true
	case errors.Is(err, authcontract.ErrInvalidToken) || errors.Is(err, authcontract.ErrTokenRevoked):
		_ = conn.Close(websocket.StatusPolicyViolation, "token không hợp lệ")
	default:
		slog.ErrorContext(ctx, "ws: không kiểm được token", slog.Any("error", err))
		_ = conn.Close(websocket.StatusInternalError, "lỗi nội bộ")
	}
	return nil, false
}
