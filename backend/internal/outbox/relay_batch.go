package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/events"
)

const (
	// txSlack là thời gian DB được thêm ngoài hạn publish của lô (claim + ghi kết quả + COMMIT).
	txSlack = 10 * time.Second
	// notePushOnly ghi vào last_error của event chỉ-push không ai nhận: đã xử lý xong theo thiết kế best-effort.
	notePushOnly        = "unroutable: push-only"
	reasonUnroutable    = "unroutable: type bền không có queue nhận"
	reasonNacked        = "nack: broker từ chối hoặc channel đóng trước khi xác nhận"
	reasonUnconfirmed   = "chưa có xác nhận trong hạn lô"
	reasonEnvelopeError = "không dựng được envelope"
)

// runBatch nối RabbitMQ (NGOÀI transaction: không giữ khóa row lúc dial), rồi trong một transaction claim lô, publish với
// hạn chung, ghi kết quả từng row, COMMIT (nhả khóa). Trả số row đã claim; lỗi RabbitMQ bọc trong errBroker.
func (r *Relay) runBatch(ctx context.Context) (int, error) {
	if err := r.pub.Connect(ctx); err != nil {
		return 0, errBroker{err}
	}
	// Transaction KHÔNG theo ctx của Run: database/sql ROLLBACK khi ctx bị hủy, mất kết quả các message đã gửi (dừng app
	// giữa lô thì mọi message bị gửi lại). Lô đang chạy làm xong rồi Run mới trả về.
	txCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), batchTimeout+txSlack)
	defer cancel()
	var claimed int
	var pubErr error
	err := r.repo.Transaction(txCtx, func(tx *repository.OutboxRepository) error {
		rows, err := tx.ClaimDue(txCtx, batchSize)
		if err != nil || len(rows) == 0 {
			return err
		}
		claimed = len(rows)
		msgs, sent, broken := toMessages(rows)
		if err := r.markFailed(txCtx, tx, broken, reasonEnvelopeError); err != nil {
			return err
		}
		if len(msgs) == 0 {
			return nil
		}
		pubCtx, cancelPub := context.WithTimeout(txCtx, batchTimeout)
		results, perr := r.pub.PublishBatch(pubCtx, msgs)
		cancelPub()
		pubErr = perr
		return r.record(txCtx, tx, sent, results)
	})
	if err != nil {
		return claimed, fmt.Errorf("lô outbox: %w", err)
	}
	if pubErr != nil {
		return claimed, errBroker{pubErr}
	}
	return claimed, nil
}

// toMessages dựng envelope cho từng row; sent khớp thứ tự msgs, broken là row không dựng được (payload hỏng).
func toMessages(rows []models.OutboxEvent) (msgs []Message, sent []models.OutboxEvent, broken []string) {
	for _, row := range rows {
		env := events.Envelope{ID: row.ID, Type: row.Type, Version: row.Version, OccurredAt: row.CreatedAt.UTC(),
			Payload: json.RawMessage(row.Payload)}
		if row.RequestID != nil {
			env.RequestID = *row.RequestID
		}
		body, err := json.Marshal(env)
		if err != nil {
			broken = append(broken, row.ID)
			continue
		}
		msgs = append(msgs, Message{ID: row.ID, Type: row.Type, OccurredAt: env.OccurredAt, Body: body})
		sent = append(sent, row)
	}
	return msgs, sent, broken
}

// record ghi kết quả publish vào các row đang khóa:
//   - ack, không bị trả lại → published.
//   - bị trả lại: type bền → lỗi, thử lại sau (queue bền chưa có hoặc đã bị xóa); type chỉ-push → published + ghi chú
//     (không gateway nào online là đúng thiết kế best-effort; không thì relay thử lại mãi và chặn hàng đợi).
//   - nack / chưa xác nhận → lỗi, thử lại sau. Chưa gửi → giữ nguyên.
func (r *Relay) record(ctx context.Context, tx *repository.OutboxRepository, rows []models.OutboxEvent, results []Result) error {
	var published, pushOnly, unroutable, nacked, unconfirmed []string
	for i, row := range rows {
		switch res := results[i]; {
		case res.Outcome == Acked && !res.Returned:
			published = append(published, row.ID)
		case res.Outcome == Acked && !r.Durable(row.Type):
			pushOnly = append(pushOnly, row.ID)
			slog.DebugContext(ctx, "outbox: event chỉ-push không có queue nhận", slog.String("id", row.ID), slog.String("type", row.Type))
		case res.Outcome == Acked:
			unroutable = append(unroutable, row.ID)
			slog.ErrorContext(ctx, "outbox: event bền bị broker trả lại", slog.String("id", row.ID), slog.String("type", row.Type),
				slog.Any("error", res.Err))
		case res.Outcome == Nacked:
			nacked = append(nacked, row.ID)
		case res.Outcome == Unconfirmed:
			unconfirmed = append(unconfirmed, row.ID)
		}
	}
	if err := tx.MarkPublished(ctx, published, ""); err != nil {
		return err
	}
	if err := tx.MarkPublished(ctx, pushOnly, notePushOnly); err != nil {
		return err
	}
	for reason, ids := range map[string][]string{reasonUnroutable: unroutable, reasonNacked: nacked, reasonUnconfirmed: unconfirmed} {
		if err := r.markFailed(ctx, tx, ids, reason); err != nil {
			return err
		}
	}
	return nil
}

func (r *Relay) markFailed(ctx context.Context, tx *repository.OutboxRepository, ids []string, reason string) error {
	if len(ids) == 0 {
		return nil
	}
	slog.WarnContext(ctx, "outbox: publish lỗi, thử lại sau", slog.String("reason", reason), slog.Any("ids", ids))
	return tx.MarkFailed(ctx, ids, reason)
}
