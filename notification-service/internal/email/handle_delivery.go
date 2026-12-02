package email

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/mailer"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/idempotency"
)

const (
	consumerName = "email"
	templateName = "notification"
)

// uuidRe: cột processed_events.event_id là uuid; id sai dạng mà đưa xuống DB sẽ lỗi mãi (requeue vô hạn) nên chặn từ đầu.
var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// outgoing là một email đã dựng xong, sẵn sàng gửi: dùng chung cho mọi loại event (notification, digest).
type outgoing struct {
	Template string // tên template ghi vào email_deliveries
	To       string
	Subject  string
	HTML     string
	Text     string
	// AfterSent chạy sau khi commit (nil = không có gì phải phát, vd. digest); lỗi → requeue, bản giao lại rơi vào duplicate.
	AfterSent func(ctx context.Context, messageID string, sentAt time.Time) error
}

// job là một event đã giải mã. build chạy SAU khi claim: kiểm dữ liệu rồi dựng email, lỗi = dữ liệu hỏng (park, lỗi đã
// mang sẵn lý do). duplicate xử lý bản trùng của event đã xử lý xong.
type job struct {
	env       events.Envelope
	skip      bool // không có email để gửi: chỉ giữ claim
	build     func() (outgoing, error)
	duplicate func(ctx context.Context) error
}

// handle xử lý một delivery theo 6 bước của thiết kế. Trả nil = xong (worker ack); trả lỗi = LỖI HẠ TẦNG (worker ngủ
// backoff rồi Nack requeue, không tiêu lượt retry). Message hỏng và lỗi SMTP không phải lỗi hạ tầng: đã đưa vào DLQ / retry
// bên trong rồi trả nil.
func (c *Consumer) handle(ctx context.Context, d amqp.Delivery) error {
	// Bước 1: message hỏng → DLQ.
	j, err := c.decode(d.Body)
	if err != nil {
		return c.park(ctx, d, j.env.ID, parkReason("message không hợp lệ: %v", err))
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
	claimed, err := idempotency.Claim(txCtx, tx, j.env.ID, consumerName)
	if err != nil {
		if code, permanent := permanentDBError(err); permanent { // lỗi dữ liệu: requeue vô hạn không giúp được gì
			return c.park(ctx, d, j.env.ID, parkReason("claim event bị DB từ chối (SQLSTATE %s)", code))
		}
		return err
	}
	if !claimed {
		_ = tx.Rollback(txCtx)
		return j.duplicate(ctx)
	}
	// Bước 3: không có email để gửi → giữ claim, xong.
	if j.skip {
		if err := tx.Commit(txCtx); err != nil {
			return fmt.Errorf("commit: %w", err)
		}
		return nil
	}
	return c.send(ctx, txCtx, tx, d, j)
}

// send là bước 4-5: dựng email, gửi SMTP, ghi email_deliveries trong cùng tx, commit rồi phát AfterSent.
func (c *Consumer) send(ctx, txCtx context.Context, tx pgx.Tx, d amqp.Delivery, j job) error {
	env := j.env
	o, err := j.build() // trước SMTP: xem validatePayload
	if err != nil {
		return c.park(ctx, d, env.ID, parkReason("%v", err))
	}
	n := retryCount(d.Headers)
	msgID := c.messageID(env.ID)
	sendCtx, cancel := context.WithTimeout(txCtx, c.opts.SendTimeout)
	defer cancel()
	sendErr := c.mailer.Send(sendCtx, mailer.Message{To: []string{o.To}, Subject: o.Subject, Body: o.Text, HTML: o.HTML, MessageID: msgID})
	if sendErr != nil {
		_ = tx.Rollback(txCtx) // không để lại dấu processed_events: retry / redrive claim lại được
		// SMTP server hay lặp lại địa chỉ trong phản hồi: ẩn đi trước khi lỗi vào log / last_error / x-park-reason.
		return c.failSend(ctx, d, env, o, n, errors.New(redactAddress(sendErr.Error(), o.To)))
	}
	sentAt := nowFn().Truncate(time.Microsecond) // khớp độ chính xác timestamptz của created_at
	row := delivery{EventID: env.ID, EventType: env.Type, Template: o.Template, To: o.To, Subject: o.Subject,
		MessageID: msgID, Status: "sent", Attempts: n + 1, CreatedAt: sentAt}
	if _, err := tx.Exec(txCtx, insertDeliverySQL, row.args()...); err != nil {
		if code, permanent := permanentDBError(err); permanent { // lưới an toàn sau validate
			_ = tx.Rollback(txCtx)
			return c.park(ctx, d, env.ID, parkReason("ghi email_deliveries bị DB từ chối (SQLSTATE %s)", code))
		}
		return fmt.Errorf("ghi email_deliveries: %w", err)
	}
	if err := tx.Commit(txCtx); err != nil {
		// SMTP đã nhận nhưng commit hỏng: bản redeliver sẽ gửi lại (nguồn trùng đã ghi nhận trong README).
		return fmt.Errorf("commit: %w", err)
	}
	if o.AfterSent == nil {
		return nil
	}
	// Commit xong mà phát lỗi thì redeliver rơi vào bước 2 và phát lại: at-least-once.
	return o.AfterSent(ctx, msgID, sentAt)
}

// failSend là bước 5: SMTP lỗi → bản sao vào retry n (n < số bậc) hoặc DLQ kèm dòng "dead".
func (c *Consumer) failSend(ctx context.Context, d amqp.Delivery, env events.Envelope, o outgoing, n int, sendErr error) error {
	if n < len(c.opts.RetryDelays) {
		return c.publishRetry(ctx, d, env.ID, n, sendErr)
	}
	if err := c.park(ctx, d, env.ID, parkReason("gửi email lỗi sau %d lần: %v", n+1, sendErr)); err != nil {
		return err
	}
	row := delivery{EventID: env.ID, EventType: env.Type, Template: o.Template, To: o.To, Subject: o.Subject,
		MessageID: c.messageID(env.ID), Status: "dead", Attempts: n + 1, LastError: truncateError(sendErr), CreatedAt: nowFn()}
	if _, err := c.pool.Exec(ctx, insertDeliverySQL, row.args()...); err != nil {
		// Best-effort: message đã nằm an toàn trong DLQ, chỉ thiếu dòng lịch sử.
		slog.ErrorContext(ctx, "ghi email_deliveries(dead) lỗi", slog.String("event_id", env.ID), slog.Any("error", err))
	}
	return nil
}

// decode kiểm envelope (type, version, id) rồi giao cho hàm dựng job của từng loại event; lỗi nào cũng là message hỏng
// (đưa DLQ, không retry). Job trả về luôn mang env để lỗi còn có event id.
func (c *Consumer) decode(body []byte) (job, error) {
	var env events.Envelope
	if err := json.Unmarshal(body, &env); err != nil {
		return job{env: env}, fmt.Errorf("JSON hỏng: %w", err)
	}
	var version int
	switch env.Type {
	case events.TypeNotificationCreated:
		version = events.NotificationCreatedVersion
	case events.TypeDigestCreated:
		version = events.DigestCreatedVersion
	default:
		return job{env: env}, fmt.Errorf("type lạ %q", env.Type)
	}
	if env.Version != version {
		return job{env: env}, fmt.Errorf("version lạ %d", env.Version)
	}
	if !uuidRe.MatchString(env.ID) {
		return job{env: env}, errors.New("id event không phải uuid")
	}
	if env.Type == events.TypeDigestCreated {
		return c.digestJob(env)
	}
	return c.notificationJob(env)
}
