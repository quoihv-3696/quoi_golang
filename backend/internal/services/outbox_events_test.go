package services_test

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"testing"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/events"
)

// outboxRows là các event trong outbox theo type, cũ trước.
func outboxRows(t *testing.T, db *gorm.DB, typ string) []models.OutboxEvent {
	t.Helper()
	var rows []models.OutboxEvent
	if err := db.Where("type = ?", typ).Order("created_at, id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

func notificationPayload(t *testing.T, e models.OutboxEvent) events.NotificationCreated {
	t.Helper()
	var p events.NotificationCreated
	if err := json.Unmarshal(e.Payload, &p); err != nil {
		t.Fatalf("payload %s: %v", e.Payload, err)
	}
	return p
}

func TestSubmit_WritesOneNotificationCreatedEvent(t *testing.T) {
	f := newSubmitFixture(t, oneMiB)
	res, err := f.svc.Submit(auth.WithRequestID(asCitizen(f.citizen), "req-submit-1"), f.citizen, f.service.ID, validFormData, "", "", validParts())
	if err != nil {
		t.Fatal(err)
	}
	f.emails.Wait()
	var n models.Notification
	if err := f.db.First(&n).Error; err != nil {
		t.Fatal(err)
	}
	rows := outboxRows(t, f.db, events.TypeNotificationCreated)
	if len(rows) != 1 {
		t.Fatalf("có %d event notification.created; muốn 1", len(rows))
	}
	e := rows[0]
	if e.Aggregate != "notification" || e.AggregateID != fmtUint(n.ID) || e.Version != 1 ||
		e.RequestID == nil || *e.RequestID != "req-submit-1" {
		t.Errorf("event = %+v", e)
	}
	want := events.NotificationCreated{NotificationID: int64(n.ID), CitizenID: int64(f.citizen.ID), Type: string(n.Type),
		Title: n.Title, Body: n.Body, Application: events.ApplicationRef{ID: int64(res.ID), Code: res.Code, ServiceName: f.service.Name},
		Recipients: []events.Recipient{{Kind: events.RecipientCitizen, ID: int64(f.citizen.ID)}}}
	if got := notificationPayload(t, e); got.Note != "" || got.Application != want.Application || got.NotificationID != want.NotificationID ||
		got.CitizenID != want.CitizenID || got.Type != want.Type || got.Title != want.Title || got.Body != want.Body ||
		len(got.Recipients) != 1 || got.Recipients[0] != want.Recipients[0] {
		t.Errorf("payload = %+v; muốn %+v", got, want)
	}
}

func TestSubmit_NoRequestIDLeavesColumnNull(t *testing.T) {
	f := newSubmitFixture(t, oneMiB)
	if _, err := f.submit(validFormData, validParts()); err != nil {
		t.Fatal(err)
	}
	f.emails.Wait()
	rows := outboxRows(t, f.db, events.TypeNotificationCreated)
	if len(rows) != 1 || rows[0].RequestID != nil {
		t.Errorf("rows = %+v; muốn 1 dòng request_id NULL", rows)
	}
}

// Lỗi xảy ra SAU khi event đã ghi (đọc tên trạng thái) nhưng trước COMMIT: rollback kéo theo event.
func TestSubmit_FailureAfterOutboxWriteRollsEventBack(t *testing.T) {
	f := newSubmitFixture(t, oneMiB)
	errRead := errors.New("đọc trạng thái hỏng")
	must(t, f.db.Callback().Query().Before("gorm:query").Register("test:fail_status_read", func(tx *gorm.DB) {
		if tx.Statement.Table == "application_statuses" {
			_ = tx.AddError(errRead)
		}
	}))
	if _, err := f.submit(validFormData, validParts()); !errors.Is(err, errRead) {
		t.Fatalf("lỗi %v; muốn %v", err, errRead)
	}
	f.wantNothingCreated(t)
	if n := f.count(t, &models.OutboxEvent{}); n != 0 {
		t.Errorf("còn %d event sau rollback", n)
	}
}

// Mỗi quyết định tạo thông báo ghi đúng một event mang id / type của thông báo đó.
func TestWorkflowDecisions_WriteNotificationCreatedEvent(t *testing.T) {
	f := newWorkflowFixture(t)
	ctx := auth.WithRequestID(as(f.staff), "req-wf-1")
	if _, err := f.wf.RequestSupplement(ctx, f.staff, f.app.ID, "Bổ sung CT01"); err != nil {
		t.Fatal(err)
	}
	f.emails.Wait()
	ns := f.notifications(t)
	rows := outboxRows(t, f.db, events.TypeNotificationCreated)
	if len(ns) != 2 || len(rows) != 2 {
		t.Fatalf("thông báo %d, event %d; muốn 2 / 2 (nộp + bổ sung)", len(ns), len(rows))
	}
	e := rows[1]
	p := notificationPayload(t, e)
	if e.AggregateID != fmtUint(ns[1].ID) || e.RequestID == nil || *e.RequestID != "req-wf-1" ||
		p.NotificationID != int64(ns[1].ID) || p.Type != string(models.NotificationSupplementRequired) ||
		p.Note != "Bổ sung CT01" || p.Application.Code != f.app.Code || p.Application.ID != int64(f.app.ID) {
		t.Errorf("event = %+v payload = %+v", e, p)
	}
}

func TestWorkflowApproveAndReject_EachWriteOneEvent(t *testing.T) {
	f := newWorkflowFixture(t)
	f.holdBy(t, f.mgr)
	if _, err := f.wf.Approve(as(f.mgr), f.mgr, f.app.ID, ""); err != nil {
		t.Fatal(err)
	}
	f.emails.Wait()
	ns := f.notifications(t)
	rows := outboxRows(t, f.db, events.TypeNotificationCreated)
	last := ns[len(ns)-1]
	if len(rows) != len(ns) || notificationPayload(t, rows[len(rows)-1]).NotificationID != int64(last.ID) ||
		notificationPayload(t, rows[len(rows)-1]).Type != string(models.NotificationApproved) {
		t.Errorf("event = %d, thông báo = %d, cuối = %+v", len(rows), len(ns), last)
	}
}

func TestRevokeAll_WritesSessionsRevokedEvent(t *testing.T) {
	f := newFixture(t)
	citizen, _ := loginCitizen(t, f)
	rv := newTestRevoker(f.db)
	rv.RevokeAll(auth.WithRequestID(context.Background(), "req-rv"), auth.TokenCitizen, citizen.ID, 1763451000123456)

	rows := outboxRows(t, f.db, events.TypeAccountSessionsRevoked)
	if len(rows) != 1 {
		t.Fatalf("có %d event; muốn 1 (kể cả khi không có Redis)", len(rows))
	}
	var p events.AccountSessionsRevoked
	if err := json.Unmarshal(rows[0].Payload, &p); err != nil {
		t.Fatal(err)
	}
	if rows[0].Aggregate != "account" || rows[0].AggregateID != "citizen:"+fmtUint(citizen.ID) || rows[0].Version != 1 ||
		rows[0].RequestID == nil || *rows[0].RequestID != "req-rv" {
		t.Errorf("event = %+v", rows[0])
	}
	if p.AccountType != "citizen" || p.AccountID != int64(citizen.ID) || p.CutoffPWV != 1763451000123456 ||
		len(p.Recipients) != 1 || p.Recipients[0] != (events.Recipient{Kind: events.RecipientCitizen, ID: int64(citizen.ID)}) {
		t.Errorf("payload = %+v", p)
	}
}

// Ghi outbox lỗi không được chặn các bước còn lại và chỉ ghi log.
func TestRevokeAll_OutboxFailureStillRevokesTokens(t *testing.T) {
	f := newFixture(t)
	citizen, _ := loginCitizen(t, f)
	errAdd := errors.New("ghi outbox hỏng")
	must(t, f.db.Callback().Create().Before("gorm:create").Register("test:fail_outbox", func(tx *gorm.DB) {
		if tx.Statement.Table == "outbox_events" {
			_ = tx.AddError(errAdd)
		}
	}))
	rv := newTestRevoker(f.db)
	rv.RevokeAllNow(context.Background(), auth.TokenCitizen, citizen.ID)
	var active int64
	f.db.Model(&models.RefreshToken{}).Where("account_id = ? AND revoked_at IS NULL", citizen.ID).Count(&active)
	if active != 0 {
		t.Errorf("còn %d refresh token chưa thu hồi", active)
	}
}

func fmtUint(n uint) string { return strconv.FormatUint(uint64(n), 10) }
