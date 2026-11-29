package services_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Send khóa dòng thread TRƯỚC khi insert tin: một tx khác đang giữ khóa thread thì Send phải chờ, và tin của Send nhận id
// SAU tin mà tx kia insert trong lúc giữ khóa (id tăng theo thứ tự commit; không có tin id nhỏ commit muộn).
func TestChatSend_LocksThreadBeforeInsertingMessage(t *testing.T) {
	f := newChatFixture(t)
	ctx := context.Background()
	open, err := f.svc.OpenDirect(ctx, f.StaffA1, f.StaffB.ID)
	if err != nil {
		t.Fatal(err)
	}
	holder := f.DB.Begin()
	if holder.Error != nil {
		t.Fatal(holder.Error)
	}
	defer holder.Rollback()
	hs := repository.NewApplicationStore(holder)
	if err := hs.Chat.LockThread(ctx, open.Thread.ID); err != nil {
		t.Fatal(err)
	}

	type result struct {
		id  uint
		err error
	}
	done := make(chan result, 1)
	go func() {
		row, err := f.svc.Send(ctx, f.StaffA1, open.Thread.ID, "đến sau")
		var id uint
		if row != nil {
			id = row.ID
		}
		done <- result{id, err}
	}()

	select {
	case r := <-done:
		t.Fatalf("Send xong (%+v) trong khi tx khác đang giữ khóa thread", r)
	case <-time.After(300 * time.Millisecond):
	}
	held := models.ChatMessage{ThreadID: open.Thread.ID, SenderID: f.StaffB.ID, Body: "giữ khóa"}
	if err := hs.Chat.CreateMessage(ctx, &held); err != nil {
		t.Fatal(err)
	}
	if err := holder.Commit().Error; err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-done:
		if r.err != nil {
			t.Fatal(r.err)
		}
		if r.id <= held.ID {
			t.Errorf("id tin của Send = %d <= %d: insert trước khi khóa thread", r.id, held.ID)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Send không tiếp tục sau khi khóa được nhả")
	}
}

// Thread 1-1: đối phương bị khóa / xóa mềm sau khi mở thì Send bị từ chối (404 như OpenDirect), không ghi gì.
func TestChatSend_DirectRejectsInactivePeer(t *testing.T) {
	f := newChatFixture(t)
	ctx := context.Background()
	for _, tc := range []struct {
		name, email string
		deactivate  func(*models.StaffAccount)
	}{
		{"bị khóa", "peer-locked@dvc.local", func(s *models.StaffAccount) {
			testutil.RequireOK(t, f.DB.Model(s).Update("status", models.AccountLocked))
		}},
		{"đã xóa", "peer-deleted@dvc.local", func(s *models.StaffAccount) { testutil.RequireOK(t, f.DB.Delete(s)) }},
	} {
		name := tc.name
		peer := testutil.Staff(t, f.DB, tc.email, models.RoleStaff, nil)
		open, err := f.svc.OpenDirect(ctx, f.StaffA1, peer.ID)
		if err != nil {
			t.Fatal(err)
		}
		tc.deactivate(peer)
		_, err = f.svc.Send(ctx, f.StaffA1, open.Thread.ID, "còn đó không")
		wantChatErr(t, err, http.StatusNotFound, "")
		var msgs, evs int64
		testutil.RequireOK(t, f.DB.Model(&models.ChatMessage{}).Count(&msgs))
		testutil.RequireOK(t, f.DB.Model(&models.OutboxEvent{}).Count(&evs))
		if msgs != 0 || evs != 0 {
			t.Errorf("đối phương %s: tin=%d event=%d; muốn 0", name, msgs, evs)
		}
	}
}
