// Package libcompat_test là test hợp đồng hành vi thư viện mà thiết kế phase 05 (relay outbox) và phase 07 (gateway
// WebSocket) dựa vào. Nâng version Echo / coder/websocket / amqp091-go mà test này đỏ thì xem lại thiết kế các phase đó
// trước khi sửa test. Đã xác nhận với Echo v5.4.0, coder/websocket v1.8.15, amqp091-go v1.16.0, RabbitMQ 4:
//
//  1. websocket.Accept(c.Response(), c.Request(), nil) chạy thẳng trong handler Echo v5 (Response có Unwrap tới writer
//     hijack được); handler trả nil sau khi upgrade.
//  2. Publish mandatory=true tới routing key không có queue: broker vẫn ack (confirm = true) và basic.return tới
//     NotifyReturn TRƯỚC ack, nên khi WaitContext trả về thì return đã nằm sẵn trong channel (buffer ≥ 1; channel
//     NotifyReturn không buffer mà không ai đọc thì treo cả kết nối).
//  3. PublishWithDeferredConfirmWithContext + DeferredConfirmation.WaitContext: message route được → ack true.
//  4. Publish bị nghẽn (broker ngừng đọc, buffer socket đầy) KHÔNG tôn trọng ctx: ctx chỉ được kiểm trước khi ghi. Gỡ
//     bằng Connection.CloseDeadline (đặt hạn lên socket): publish đang nghẽn trả lỗi ngay sau hạn.
//  5. RabbitMQ 4 từ chối queue vừa không bền vừa không exclusive (feature transient_nonexcl_queues bị tắt): queue phải
//     bền (email) hoặc exclusive (queue riêng mỗi instance gateway, phase 07). Lỗi này là 541 INTERNAL_ERROR ở mức
//     connection: broker đóng CẢ kết nối (khác PRECONDITION_FAILED chỉ đóng channel), nên khai báo trên channel riêng
//     không cô lập được nó.
package libcompat_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/labstack/echo/v5"
)

// 1. Echo v5 + coder/websocket: upgrade trong handler, đọc / ghi qua kết nối đã hijack.
func TestEchoV5_CoderWebsocketAccept(t *testing.T) {
	e := echo.New()
	e.GET("/ws", func(c *echo.Context) error {
		conn, err := websocket.Accept(c.Response(), c.Request(), nil)
		if err != nil {
			return nil // Accept đã tự ghi phản hồi lỗi
		}
		defer func() { _ = conn.CloseNow() }()
		typ, msg, err := conn.Read(c.Request().Context())
		if err != nil {
			return nil
		}
		_ = conn.Write(c.Request().Context(), typ, append([]byte("echo:"), msg...))
		_ = conn.Close(websocket.StatusNormalClosure, "")
		return nil
	})
	srv := httptest.NewServer(e)
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = ws.CloseNow() }()
	if err := ws.Write(ctx, websocket.MessageText, []byte("ping")); err != nil {
		t.Fatal(err)
	}
	if _, msg, err := ws.Read(ctx); err != nil || string(msg) != "echo:ping" {
		t.Fatalf("đọc %q, %v; muốn echo:ping", msg, err)
	}
}
