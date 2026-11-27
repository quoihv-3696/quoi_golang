package email

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/emailtemplate"
	"github.com/awesome-academy/quoi_golang/events/mailer"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/idempotency"
)

const (
	consumerName = "email"
	templateName = "notification"
)

// uuidRe: cột processed_events.event_id là uuid; id sai dạng mà đưa xuống DB sẽ lỗi mãi (requeue vô hạn) nên chặn từ đầu.
var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// handle xử lý một delivery theo 6 bước của thiết kế. Trả nil = xong (worker ack); trả lỗi = LỖI HẠ TẦNG (worker ngủ
// backoff rồi Nack requeue, không tiêu lượt retry). Message hỏng và lỗi SMTP không phải lỗi hạ tầng: đã đưa vào DLQ / retry
// bên trong rồi trả nil.
func (c *Consumer) handle(ctx context.Context, d amqp.Delivery) error {
	// Bước 1: message hỏng → DLQ.
	env, payload, err := decode(d.Body)
	if err != nil {
		return c.park(ctx, d, env.ID, parkReason("message không hợp lệ: %v", err))
	}
	txCtx, cancel := context.WithTimeout(ctx, c.opts.TxTimeout)
	defer cancel()
	tx, err := c.pool.Begin(txCtx)
	if err != nil {
		return fmt.Errorf("mở transaction: %w", err)
	}
	defer func() { // sau Commit trả ErrTxClosed, bỏ qua; hủy ctx lúc dừng vẫn rollback được
		rbCtx, rbCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer rbCancel()
		_ = tx.Rollback(rbCtx)
	}()

	// Bước 2: claim. Bản trùng chặn ở đây tới khi bản đầu commit / rollback.
	claimed, err := idempotency.Claim(txCtx, tx, env.ID, consumerName)
	if err != nil {
		if code, permanent := permanentDBError(err); permanent { // lỗi dữ liệu: requeue vô hạn không giúp được gì
			return c.park(ctx, d, env.ID, parkReason("claim event bị DB từ chối (SQLSTATE %s)", code))
		}
		return err
	}
	if !claimed {
		_ = tx.Rollback(txCtx)
		return c.reEmit(ctx, env, payload)
	}
	// Bước 3: không có email để gửi → giữ claim, xong.
	if !wantsEmail(payload) {
		if err := tx.Commit(txCtx); err != nil {
			return fmt.Errorf("commit: %w", err)
		}
		return nil
	}
	return c.send(ctx, txCtx, tx, d, env, payload)
}

// send là bước 4-5: render, gửi SMTP, ghi email_deliveries trong cùng tx, commit rồi phát notification.emailed.
func (c *Consumer) send(ctx, txCtx context.Context, tx pgx.Tx, d amqp.Delivery, env events.Envelope, p events.NotificationCreated) error {
	to := p.Email.To
	if err := validatePayload(p); err != nil { // trước SMTP: xem validatePayload
		return c.park(ctx, d, env.ID, parkReason("nội dung event không hợp lệ: %v", err))
	}
	if _, err := mail.ParseAddress(to); err != nil {
		return c.park(ctx, d, env.ID, parkReason("địa chỉ nhận không hợp lệ")) // không kèm địa chỉ / lỗi parse (dữ liệu cá nhân)
	}
	html, text, err := emailtemplate.Notification(emailtemplate.NotificationData{
		FullName: p.Email.FullName, Title: p.Title, Body: p.Body, Code: p.Application.Code, URL: p.Email.URL,
	})
	if err != nil {
		return c.park(ctx, d, env.ID, parkReason("render email lỗi: %v", err))
	}
	n := retryCount(d.Headers)
	msgID := c.messageID(env.ID)
	sendCtx, cancel := context.WithTimeout(txCtx, c.opts.SendTimeout)
	defer cancel()
	sendErr := c.mailer.Send(sendCtx, mailer.Message{To: []string{to}, Subject: p.Title, Body: text, HTML: html, MessageID: msgID})
	if sendErr != nil {
		_ = tx.Rollback(txCtx) // không để lại dấu processed_events: retry / redrive claim lại được
		// SMTP server hay lặp lại địa chỉ trong phản hồi: ẩn đi trước khi lỗi vào log / last_error / x-park-reason.
		return c.failSend(ctx, d, env, p, n, errors.New(redactAddress(sendErr.Error(), to)))
	}
	sentAt := nowFn().Truncate(time.Microsecond) // khớp độ chính xác timestamptz của created_at
	row := delivery{EventID: env.ID, EventType: env.Type, Template: templateName, To: to, Subject: p.Title,
		MessageID: msgID, Status: "sent", Attempts: n + 1, CreatedAt: sentAt}
	if _, err := tx.Exec(txCtx, insertDeliverySQL, row.args()...); err != nil {
		if code, permanent := permanentDBError(err); permanent { // lưới an toàn sau validatePayload
			_ = tx.Rollback(txCtx)
			return c.park(ctx, d, env.ID, parkReason("ghi email_deliveries bị DB từ chối (SQLSTATE %s)", code))
		}
		return fmt.Errorf("ghi email_deliveries: %w", err)
	}
	if err := tx.Commit(txCtx); err != nil {
		// SMTP đã nhận nhưng commit hỏng: bản redeliver sẽ gửi lại (nguồn trùng đã ghi nhận trong README).
		return fmt.Errorf("commit: %w", err)
	}
	// Commit xong mà phát lỗi thì redeliver rơi vào bước 2 và phát lại: at-least-once.
	return c.publishEmailed(ctx, env, p.NotificationID, msgID, sentAt)
}

// failSend là bước 5: SMTP lỗi → bản sao vào retry n (n < số bậc) hoặc DLQ kèm dòng "dead".
func (c *Consumer) failSend(ctx context.Context, d amqp.Delivery, env events.Envelope, p events.NotificationCreated, n int, sendErr error) error {
	if n < len(c.opts.RetryDelays) {
		return c.publishRetry(ctx, d, env.ID, n, sendErr)
	}
	if err := c.park(ctx, d, env.ID, parkReason("gửi email lỗi sau %d lần: %v", n+1, sendErr)); err != nil {
		return err
	}
	row := delivery{EventID: env.ID, EventType: env.Type, Template: templateName, To: p.Email.To, Subject: p.Title,
		MessageID: c.messageID(env.ID), Status: "dead", Attempts: n + 1, LastError: truncateError(sendErr), CreatedAt: nowFn()}
	if _, err := c.pool.Exec(ctx, insertDeliverySQL, row.args()...); err != nil {
		// Best-effort: message đã nằm an toàn trong DLQ, chỉ thiếu dòng lịch sử.
		slog.ErrorContext(ctx, "ghi email_deliveries(dead) lỗi", slog.String("event_id", env.ID), slog.Any("error", err))
	}
	return nil
}

// reEmit xử lý bản trùng đã được xử lý xong: nếu email đã gửi thì phát lại notification.emailed (bản trước có thể đã
// mất giữa chừng); không thì bỏ qua.
func (c *Consumer) reEmit(ctx context.Context, env events.Envelope, p events.NotificationCreated) error {
	if !wantsEmail(p) {
		return nil
	}
	msgID, sentAt, ok, err := c.sentDelivery(ctx, env.ID)
	if err != nil {
		return err
	}
	if !ok {
		msgID, sentAt = c.messageID(env.ID), nowFn()
	}
	return c.publishEmailed(ctx, env, p.NotificationID, msgID, sentAt)
}

func wantsEmail(p events.NotificationCreated) bool {
	return p.Email != nil && p.Email.Deliver && p.Email.To != ""
}

// decode kiểm envelope (type, version, id) và payload; lỗi nào cũng là message hỏng (đưa DLQ, không retry).
func decode(body []byte) (events.Envelope, events.NotificationCreated, error) {
	var env events.Envelope
	var p events.NotificationCreated
	if err := json.Unmarshal(body, &env); err != nil {
		return env, p, fmt.Errorf("JSON hỏng: %w", err)
	}
	if env.Type != events.TypeNotificationCreated {
		return env, p, fmt.Errorf("type lạ %q", env.Type)
	}
	if env.Version != events.NotificationCreatedVersion {
		return env, p, fmt.Errorf("version lạ %d", env.Version)
	}
	if !uuidRe.MatchString(env.ID) {
		return env, p, errors.New("id event không phải uuid")
	}
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		return env, p, fmt.Errorf("payload hỏng: %w", err)
	}
	return env, p, nil
}
