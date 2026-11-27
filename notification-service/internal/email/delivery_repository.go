package email

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// delivery là một dòng email_deliveries sẽ ghi.
type delivery struct {
	EventID   string
	EventType string
	Template  string
	To        string
	Subject   string
	MessageID string
	Status    string // "sent" | "dead"
	Attempts  int
	LastError string // rỗng = NULL
	CreatedAt time.Time
}

const insertDeliverySQL = `INSERT INTO email_deliveries
	(event_id, event_type, template, to_email, subject, message_id, status, attempts, last_error, created_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, ''), $10)`

func (d delivery) args() []any {
	return []any{d.EventID, d.EventType, d.Template, d.To, d.Subject, d.MessageID, d.Status, d.Attempts, d.LastError, d.CreatedAt}
}

// sentDelivery tìm dòng "sent" của event để phát lại notification.emailed khi gặp bản trùng; ok=false nếu chưa có.
func (c *Consumer) sentDelivery(ctx context.Context, eventID string) (messageID string, sentAt time.Time, ok bool, err error) {
	err = c.pool.QueryRow(ctx,
		`SELECT message_id, created_at FROM email_deliveries WHERE event_id = $1 AND status = 'sent' ORDER BY id LIMIT 1`,
		eventID).Scan(&messageID, &sentAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", time.Time{}, false, nil
	}
	if err != nil {
		return "", time.Time{}, false, fmt.Errorf("đọc email_deliveries: %w", err)
	}
	return messageID, sentAt, true, nil
}
