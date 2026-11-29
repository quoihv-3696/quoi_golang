package services

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/events"
)

// addOutboxEvent ghi một event vào outbox bằng repository `outbox`. Gọi với repository gắn vào transaction của thay đổi
// dữ liệu để rollback thì event cũng mất. Version ghi tường minh (không dựa default của DB); request id lấy từ ctx
// (nil khi không có, vd. job nền) để log của consumer nối lại được với request gốc.
func addOutboxEvent(ctx context.Context, outbox *repository.OutboxRepository, aggregate, aggregateID, typ string,
	version int, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("mã hóa payload event %s: %w", typ, err)
	}
	e := models.OutboxEvent{Aggregate: aggregate, AggregateID: aggregateID, Type: typ, Version: version, Payload: raw}
	if id := auth.RequestID(ctx); id != "" {
		e.RequestID = &id
	}
	return outbox.Add(ctx, &e)
}

// addNotificationCreated ghi event notification.created cho thông báo vừa lưu (n.ID đã có), cùng transaction với
// CreateNotification. note là ghi chú của cán bộ (rỗng thì bỏ khỏi payload); email là khối gửi email do
// NotificationDelivery.EmailBlock dựng.
func addNotificationCreated(ctx context.Context, outbox *repository.OutboxRepository, n models.Notification,
	serviceName, code, note string, email *events.EmailDelivery) error {
	if n.ApplicationID == nil {
		return fmt.Errorf("thông báo %d không gắn hồ sơ", n.ID)
	}
	payload := events.NotificationCreated{
		NotificationID: int64(n.ID), CitizenID: int64(n.CitizenID), Type: string(n.Type), Title: n.Title, Body: n.Body,
		Note:        note,
		Application: events.ApplicationRef{ID: int64(*n.ApplicationID), Code: code, ServiceName: serviceName},
		Recipients:  []events.Recipient{{Kind: events.RecipientCitizen, ID: int64(n.CitizenID)}},
		Email:       email,
	}
	return addOutboxEvent(ctx, outbox, "notification", fmt.Sprint(n.ID), events.TypeNotificationCreated,
		events.NotificationCreatedVersion, payload)
}
