package realtime

import (
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/awesome-academy/quoi_golang/events"
)

var resyncMessage = []byte(`{"type":"resync"}`)

// pushData là data của message notification.created tới client: chỉ id, nội dung client lấy lại qua REST (REST kiểm quyền).
type pushData struct {
	NotificationID int64 `json:"notification_id"`
	ApplicationID  int64 `json:"application_id"`
}

// handlePush chuyển một event từ RabbitMQ thành thao tác trên Hub. Event hỏng chỉ log WARN (không ghi nội dung: có thể
// chứa dữ liệu cá nhân) — autoAck nên không có gì để nack; type lạ bị bỏ qua.
func (p *PushConsumer) handlePush(body []byte) {
	var env events.Envelope
	if err := json.Unmarshal(body, &env); err != nil {
		slog.Warn("ws: event push không đọc được envelope", slog.Any("error", err))
		return
	}
	var err error
	switch env.Type {
	case events.TypeNotificationCreated:
		err = p.pushNotification(env.Payload)
	case events.TypeAccountSessionsRevoked:
		err = p.revokeSessions(env.Payload)
	case events.TypeChatMessageCreated:
		err = p.pushChat(env.Payload)
	case events.TypeDigestCreated:
		err = p.pushDigest(env.Payload)
	default:
		slog.Debug("ws: bỏ qua event push không hỗ trợ", slog.String("type", env.Type))
	}
	if err != nil {
		slog.Warn("ws: event push không hợp lệ", slog.String("type", env.Type), slog.String("event_id", env.ID), slog.Any("error", err))
	}
}

// pushNotification gửi {"type":"notification.created","data":{notification_id,application_id}} tới socket của các người
// nhận là công dân.
func (p *PushConsumer) pushNotification(payload json.RawMessage) error {
	var n events.NotificationCreated
	if err := json.Unmarshal(payload, &n); err != nil {
		return fmt.Errorf("payload notification.created: %w", err)
	}
	msg, err := json.Marshal(struct {
		Type string   `json:"type"`
		Data pushData `json:"data"`
	}{events.TypeNotificationCreated, pushData{n.NotificationID, n.Application.ID}})
	if err != nil {
		return err
	}
	for _, r := range n.Recipients {
		if r.Kind == events.RecipientCitizen {
			p.hub.SendTo(AccountKey(string(r.Kind), r.ID), msg)
		}
	}
	return nil
}

// revokeSessions đóng (4003) socket của tài khoản có token cũ hơn mốc thu hồi.
func (p *PushConsumer) revokeSessions(payload json.RawMessage) error {
	var r events.AccountSessionsRevoked
	if err := json.Unmarshal(payload, &r); err != nil {
		return fmt.Errorf("payload account.sessions_revoked: %w", err)
	}
	if r.AccountType != "citizen" && r.AccountType != "staff" {
		return fmt.Errorf("account_type %q không hợp lệ", r.AccountType)
	}
	p.hub.CloseAccount(AccountKey(r.AccountType, r.AccountID), r.CutoffPWV)
	return nil
}

// chatData là data của message chat.message.created tới client: chỉ id thread + tin, nội dung client tải qua REST.
type chatData struct {
	ThreadID  int64 `json:"thread_id"`
	MessageID int64 `json:"message_id"`
}

// pushChat gửi {"type":"chat.message.created","data":{thread_id,message_id}} tới socket của các người nhận là cán bộ
// (API đã lọc participants ∩ audience lúc gửi).
func (p *PushConsumer) pushChat(payload json.RawMessage) error {
	var c events.ChatMessageCreated
	if err := json.Unmarshal(payload, &c); err != nil {
		return fmt.Errorf("payload chat.message.created: %w", err)
	}
	msg, err := json.Marshal(struct {
		Type string   `json:"type"`
		Data chatData `json:"data"`
	}{events.TypeChatMessageCreated, chatData{c.ThreadID, c.MessageID}})
	if err != nil {
		return err
	}
	for _, r := range c.Recipients {
		if r.Kind == events.RecipientStaff {
			p.hub.SendTo(AccountKey(string(r.Kind), r.ID), msg)
		}
	}
	return nil
}

// digestData là data của message digest.created tới client: chỉ tổng số + ngưỡng ngày, danh sách hồ sơ client lấy qua REST.
type digestData struct {
	Total     int `json:"total"`
	StaleDays int `json:"stale_days"`
}

// pushDigest gửi {"type":"digest.created","data":{total,stale_days}} tới socket của các người nhận là cán bộ.
func (p *PushConsumer) pushDigest(payload json.RawMessage) error {
	var d events.DigestCreated
	if err := json.Unmarshal(payload, &d); err != nil {
		return fmt.Errorf("payload digest.created: %w", err)
	}
	msg, err := json.Marshal(struct {
		Type string     `json:"type"`
		Data digestData `json:"data"`
	}{events.TypeDigestCreated, digestData{d.Total, d.StaleDays}})
	if err != nil {
		return err
	}
	for _, r := range d.Recipients {
		if r.Kind == events.RecipientStaff {
			p.hub.SendTo(AccountKey(string(r.Kind), r.ID), msg)
		}
	}
	return nil
}
