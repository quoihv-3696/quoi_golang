package email

import (
	"context"
	"encoding/json"
	"fmt"
	"net/mail"
	"time"

	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/emailtemplate"
)

// notificationJob dựng job cho notification.created: email gửi tới người nhận, xong phát notification.emailed.
func (c *Consumer) notificationJob(env events.Envelope) (job, error) {
	var p events.NotificationCreated
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		return job{env: env}, fmt.Errorf("payload hỏng: %w", err)
	}
	return job{
		env:       env,
		skip:      !wantsEmail(p),
		build:     func() (outgoing, error) { return c.buildNotification(env, p) },
		duplicate: func(ctx context.Context) error { return c.reEmit(ctx, env, p) },
	}, nil
}

func (c *Consumer) buildNotification(env events.Envelope, p events.NotificationCreated) (outgoing, error) {
	to := p.Email.To
	if err := validatePayload(p); err != nil {
		return outgoing{}, fmt.Errorf("nội dung event không hợp lệ: %w", err)
	}
	if _, err := mail.ParseAddress(to); err != nil {
		return outgoing{}, fmt.Errorf("địa chỉ nhận không hợp lệ") // không kèm địa chỉ / lỗi parse (dữ liệu cá nhân)
	}
	html, text, err := emailtemplate.Notification(emailtemplate.NotificationData{
		FullName: p.Email.FullName, Title: p.Title, Body: p.Body, Code: p.Application.Code, URL: p.Email.URL,
	})
	if err != nil {
		return outgoing{}, fmt.Errorf("render email lỗi: %w", err)
	}
	return outgoing{Template: templateName, To: to, Subject: p.Title, HTML: html, Text: text,
		AfterSent: func(ctx context.Context, msgID string, sentAt time.Time) error {
			return c.publishEmailed(ctx, env, p.NotificationID, msgID, sentAt)
		}}, nil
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
