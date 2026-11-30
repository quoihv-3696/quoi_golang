package services_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
	"github.com/awesome-academy/quoi_golang/events"
)

func participantIDs(t *testing.T, f chatFixture, threadID uint) []uint {
	t.Helper()
	var out []uint
	if err := f.DB.Model(&models.ChatParticipant{}).Where("thread_id = ?", threadID).Order("staff_account_id").
		Pluck("staff_account_id", &out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

func threadByID(t *testing.T, f chatFixture, id uint) models.ChatThread {
	t.Helper()
	var th models.ChatThread
	if err := f.DB.First(&th, id).Error; err != nil {
		t.Fatal(err)
	}
	return th
}

func chatEvents(t *testing.T, f chatFixture) []events.ChatMessageCreated {
	t.Helper()
	var out []events.ChatMessageCreated
	for _, row := range outboxRows(t, f.DB, events.TypeChatMessageCreated) {
		var p events.ChatMessageCreated
		if err := json.Unmarshal(row.Payload, &p); err != nil {
			t.Fatalf("payload %s: %v", row.Payload, err)
		}
		out = append(out, p)
	}
	return out
}

func recipientIDs(p events.ChatMessageCreated) []uint {
	var ids []uint
	for _, r := range p.Recipients {
		if r.Kind != events.RecipientStaff {
			return nil
		}
		ids = append(ids, uint(r.ID))
	}
	slices.Sort(ids)
	return ids
}

func ids(s ...*models.StaffAccount) []uint {
	out := make([]uint, len(s))
	for i, x := range s {
		out[i] = x.ID
	}
	slices.Sort(out)
	return out
}

func TestChatSend_DirectParticipantsAndOutbox(t *testing.T) {
	f := newChatFixture(t)
	ctx := auth.WithRequestID(context.Background(), "req-chat-1")
	open, err := f.svc.OpenDirect(ctx, f.StaffA1, f.StaffB.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Chưa gửi: người kia chưa là participant.
	if got := participantIDs(t, f, open.Thread.ID); !slices.Equal(got, ids(f.StaffA1)) {
		t.Fatalf("participants trước khi gửi = %v", got)
	}
	msg, err := f.svc.Send(ctx, f.StaffA1, open.Thread.ID, "  chào bạn \n")
	if err != nil || msg.Body != "chào bạn" || msg.SenderID != f.StaffA1.ID || msg.SenderName != f.StaffA1.FullName || msg.ID == 0 {
		t.Fatalf("Send = %+v, %v", msg, err)
	}
	if got := participantIDs(t, f, open.Thread.ID); !slices.Equal(got, ids(f.StaffA1, f.StaffB)) {
		t.Errorf("participants = %v; muốn cả hai", got)
	}
	if th := threadByID(t, f, open.Thread.ID); th.LastMessageAt == nil {
		t.Error("last_message_at chưa được cập nhật")
	}
	rows := outboxRows(t, f.DB, events.TypeChatMessageCreated)
	if len(rows) != 1 || rows[0].Aggregate != "chat_thread" || rows[0].Version != events.ChatMessageCreatedVersion ||
		rows[0].RequestID == nil || *rows[0].RequestID != "req-chat-1" {
		t.Fatalf("outbox = %+v", rows)
	}
	p := chatEvents(t, f)[0]
	if p.ThreadID != int64(open.Thread.ID) || p.MessageID != int64(msg.ID) || p.SenderID != int64(f.StaffA1.ID) ||
		p.Kind != events.ChatThreadDirect || p.ApplicationID != nil || !slices.Equal(recipientIDs(p), ids(f.StaffA1, f.StaffB)) {
		t.Errorf("payload = %+v", p)
	}
}

// Thread hồ sơ: participant = người gửi + người đang giữ + manager phòng hồ sơ; người nhận push = participants ∩ audience.
func TestChatSend_ApplicationParticipantsAndRecipients(t *testing.T) {
	f := newChatFixture(t)
	ctx := context.Background()
	open, err := f.svc.OpenApplicationThread(ctx, f.StaffA1, f.A1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Send(ctx, f.StaffA1, open.Thread.ID, "gửi quản lý"); err != nil {
		t.Fatal(err)
	}
	if got := participantIDs(t, f, open.Thread.ID); !slices.Equal(got, ids(f.StaffA1, f.MgrA)) {
		t.Errorf("participants = %v; muốn người gửi + manager phòng A", got)
	}
	p := chatEvents(t, f)[0]
	if p.Kind != events.ChatThreadApplication || p.ApplicationID == nil || *p.ApplicationID != int64(f.A1.ID) ||
		!slices.Equal(recipientIDs(p), ids(f.StaffA1, f.MgrA)) {
		t.Errorf("payload = %+v", p)
	}
	// Super admin xem hồ sơ rồi gửi: thành participant, mọi người nhận (gồm cả người gửi).
	if _, err := f.svc.Send(ctx, f.Super, open.Thread.ID, "tôi theo dõi"); err != nil {
		t.Fatal(err)
	}
	if got := recipientIDs(chatEvents(t, f)[1]); !slices.Equal(got, ids(f.Super, f.StaffA1, f.MgrA)) {
		t.Errorf("recipients lần 2 = %v", got)
	}
}

// Participant không còn quyền xem hồ sơ (người cũ đã ra khỏi phạm vi) vẫn giữ trạng thái đọc nhưng không nhận push.
func TestChatSend_ParticipantOutsideAudienceGetsNoPush(t *testing.T) {
	f := newChatFixture(t)
	ctx := context.Background()
	// Moved: đang ở StaffB, StaffA1 chỉ thấy qua lịch sử chuyển đi.
	open, err := f.svc.OpenApplicationThread(ctx, f.StaffA1, f.Moved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Send(ctx, f.StaffA1, open.Thread.ID, "bàn giao"); err != nil {
		t.Fatal(err)
	}
	if got := recipientIDs(chatEvents(t, f)[0]); !slices.Equal(got, ids(f.StaffA1, f.StaffB)) {
		t.Fatalf("recipients lần 1 = %v; muốn người gửi + người đang giữ", got)
	}
	testutil.RequireOK(t, f.DB.Where("application_id = ? AND (staff_account_id = ? OR recipient_id = ?)", f.Moved.ID, f.StaffA1.ID, f.StaffA1.ID).
		Delete(&models.ApplicationHistory{}))
	if _, err := f.svc.Send(ctx, f.StaffB, open.Thread.ID, "đã nhận"); err != nil {
		t.Fatal(err)
	}
	if got := recipientIDs(chatEvents(t, f)[1]); !slices.Equal(got, ids(f.StaffB)) {
		t.Errorf("recipients lần 2 = %v; StaffA1 hết quyền xem hồ sơ nên không nhận push", got)
	}
	if got := participantIDs(t, f, open.Thread.ID); !slices.Contains(got, f.StaffA1.ID) {
		t.Errorf("participants = %v; StaffA1 vẫn giữ chỗ", got)
	}
	// Và thread biến khỏi list / unread của StaffA1.
	rows, total, err := f.svc.ListThreads(ctx, f.StaffA1, pagination.Page{Page: 1, Size: 20})
	if err != nil || total != 0 || len(rows) != 0 {
		t.Errorf("list của người hết quyền: %v total=%d rows=%v", err, total, rows)
	}
}

func TestChatSend_RejectsInvalidBodyBeforeAnyWrite(t *testing.T) {
	f := newChatFixture(t)
	ctx := context.Background()
	open, _ := f.svc.OpenDirect(ctx, f.StaffA1, f.StaffB.ID)
	for _, body := range []string{"", "   ", "x\x00y", "a\u202eb"} {
		_, err := f.svc.Send(ctx, f.StaffA1, open.Thread.ID, body)
		wantChatErr(t, err, http.StatusUnprocessableEntity, "body")
	}
	var msgs, evs int64
	testutil.RequireOK(t, f.DB.Model(&models.ChatMessage{}).Count(&msgs))
	testutil.RequireOK(t, f.DB.Model(&models.OutboxEvent{}).Count(&evs))
	if msgs != 0 || evs != 0 {
		t.Errorf("tin=%d event=%d; muốn 0", msgs, evs)
	}
}

// Lỗi lúc COMMIT: không còn tin, event, participant mới hay last_message_at.
func TestChatSend_RollbackLeavesNothing(t *testing.T) {
	f := newChatFixture(t)
	ctx := context.Background()
	open, err := f.svc.OpenApplicationThread(ctx, f.StaffA1, f.A1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.withDB(withFailingCommit(t, f.DB)).Send(ctx, f.StaffA1, open.Thread.ID, "sẽ mất"); err == nil {
		t.Fatal("muốn lỗi COMMIT")
	}
	var msgs, evs int64
	testutil.RequireOK(t, f.DB.Model(&models.ChatMessage{}).Count(&msgs))
	testutil.RequireOK(t, f.DB.Model(&models.OutboxEvent{}).Count(&evs))
	th := threadByID(t, f, open.Thread.ID)
	if msgs != 0 || evs != 0 || th.LastMessageAt != nil || !slices.Equal(participantIDs(t, f, open.Thread.ID), ids(f.StaffA1)) {
		t.Errorf("tin=%d event=%d last_message_at=%v participants=%v; muốn không còn gì ngoài người mở",
			msgs, evs, th.LastMessageAt, participantIDs(t, f, open.Thread.ID))
	}
}
