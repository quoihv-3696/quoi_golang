package repository_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// sendChat lưu một tin như Send: insert + last_message_at + participant người gửi (kèm others).
func sendChat(t *testing.T, repo *repository.ChatRepository, th *models.ChatThread, sender uint, body string, others ...uint) models.ChatMessage {
	t.Helper()
	ctx := context.Background()
	m := models.ChatMessage{ThreadID: th.ID, SenderID: sender, Body: body}
	if err := repo.CreateMessage(ctx, &m); err != nil {
		t.Fatal(err)
	}
	if err := repo.TouchThread(ctx, th.ID, m.CreatedAt); err != nil {
		t.Fatal(err)
	}
	if err := repo.AddParticipants(ctx, th.ID, append([]uint{sender}, others...)); err != nil {
		t.Fatal(err)
	}
	return m
}

// Hai bên mở 1-1 cùng lúc (cả hai thứ tự id): đúng một thread, đúng một bên được created=true.
func TestChatRepository_ConcurrentDirectOpenYieldsOneThread(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	repo := repository.NewChatRepository(f.DB)
	var wg sync.WaitGroup
	var created atomic.Int32
	ids := make(chan uint, 16)
	for i := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a, b := f.StaffA1.ID, f.StaffB.ID
			if i%2 == 1 {
				a, b = b, a
			}
			th, isNew, err := repo.GetOrCreateDirect(context.Background(), a, b)
			if err != nil {
				t.Error(err)
				return
			}
			if isNew {
				created.Add(1)
			}
			ids <- th.ID
		}()
	}
	wg.Wait()
	close(ids)
	seen := map[uint]bool{}
	for id := range ids {
		seen[id] = true
	}
	var n int64
	testutil.RequireOK(t, f.DB.Model(&models.ChatThread{}).Count(&n))
	if len(seen) != 1 || n != 1 || created.Load() != 1 {
		t.Errorf("thread khác nhau=%d, hàng=%d, created=%d; muốn 1, 1, 1", len(seen), n, created.Load())
	}
}

func TestChatRepository_ApplicationThreadIsOnePerApplication(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	repo := repository.NewChatRepository(f.DB)
	first, created, err := repo.GetOrCreateApplication(context.Background(), f.A1.ID)
	if err != nil || !created {
		t.Fatalf("lần 1: %v created=%v", err, created)
	}
	again, created, err := repo.GetOrCreateApplication(context.Background(), f.A1.ID)
	if err != nil || created || again.ID != first.ID || again.Kind != models.ChatThreadApplication {
		t.Errorf("lần 2: %+v created=%v err=%v; muốn cùng thread %d", again, created, err, first.ID)
	}
}

// Thread chưa có tin nhắn không hiện; tin của người khác tính chưa đọc, tin của mình thì không; list sắp theo tin mới nhất.
func TestChatRepository_ListThreadsAndUnread(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	repo := repository.NewChatRepository(f.DB)
	ctx := context.Background()
	me := scopeActor(f.StaffA1)

	empty, _, _ := repo.GetOrCreateDirect(ctx, f.StaffA1.ID, f.StaffA2.ID)
	_ = repo.AddParticipants(ctx, empty.ID, []uint{f.StaffA1.ID})
	if rows, total, err := repo.ListThreads(ctx, me, pagination.Page{Page: 1, Size: 20}); err != nil || total != 0 || len(rows) != 0 {
		t.Fatalf("thread rỗng: %v total=%d rows=%d; muốn không hiện", err, total, len(rows))
	}

	direct, _, _ := repo.GetOrCreateDirect(ctx, f.StaffA1.ID, f.StaffB.ID)
	app, _, _ := repo.GetOrCreateApplication(ctx, f.A1.ID)
	sendChat(t, repo, direct, f.StaffB.ID, "chào", f.StaffA1.ID)
	d2 := sendChat(t, repo, direct, f.StaffB.ID, "bạn khỏe không", f.StaffA1.ID)
	sendChat(t, repo, direct, f.StaffA1.ID, "khỏe") // tin của mình: không tính chưa đọc
	a1 := sendChat(t, repo, app, f.StaffA2.ID, "hồ sơ này sao rồi", f.StaffA1.ID)

	rows, total, err := repo.ListThreads(ctx, me, pagination.Page{Page: 1, Size: 20})
	if err != nil || total != 2 || len(rows) != 2 {
		t.Fatalf("list: %v total=%d rows=%v", err, total, rows)
	}
	if rows[0].ID != app.ID || rows[0].UnreadCount != 1 || rows[0].ApplicationCode == nil || *rows[0].ApplicationCode != f.A1.Code ||
		rows[0].LastMessageID == nil || *rows[0].LastMessageID != a1.ID || rows[0].PeerID != nil {
		t.Errorf("thread hồ sơ = %+v", rows[0])
	}
	if rows[1].ID != direct.ID || rows[1].UnreadCount != 2 || rows[1].PeerID == nil || *rows[1].PeerID != f.StaffB.ID ||
		rows[1].LastBody == nil || *rows[1].LastBody != "khỏe" {
		t.Errorf("thread direct = %+v", rows[1])
	}
	if n, err := repo.UnreadTotal(ctx, me); err != nil || n != 3 {
		t.Errorf("unread total = %d, %v; muốn 3", n, err)
	}

	// Đọc tới tin d2: direct còn 0 chưa đọc; tổng còn 1.
	requireNoError(t, repo.MarkRead(ctx, direct.ID, f.StaffA1.ID, int64(d2.ID)))
	if n, _ := repo.UnreadTotal(ctx, me); n != 1 {
		t.Errorf("unread total sau khi đọc = %d; muốn 1", n)
	}
	// Phân trang: size 1 → trang 2 là thread direct, total vẫn 2.
	rows, total, err = repo.ListThreads(ctx, me, pagination.Page{Page: 2, Size: 1})
	if err != nil || total != 2 || len(rows) != 1 || rows[0].ID != direct.ID {
		t.Errorf("trang 2: %v total=%d rows=%+v", err, total, rows)
	}
}

// Thread hồ sơ biến khỏi list và không tính unread khi hồ sơ ra khỏi phạm vi (xóa mềm); thread direct không ảnh hưởng.
func TestChatRepository_ApplicationThreadLeavesListWhenScopeLost(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	repo := repository.NewChatRepository(f.DB)
	ctx := context.Background()
	app, _, _ := repo.GetOrCreateApplication(ctx, f.A1.ID)
	sendChat(t, repo, app, f.StaffA2.ID, "xin chào", f.StaffA1.ID)
	me := scopeActor(f.StaffA1)
	if n, _ := repo.UnreadTotal(ctx, me); n != 1 {
		t.Fatalf("unread = %d; muốn 1", n)
	}
	testutil.RequireOK(t, f.DB.Delete(f.A1))
	rows, total, err := repo.ListThreads(ctx, me, pagination.Page{Page: 1, Size: 20})
	if err != nil || total != 0 || len(rows) != 0 {
		t.Errorf("list sau khi xóa hồ sơ: %v total=%d rows=%v; muốn rỗng", err, total, rows)
	}
	if n, _ := repo.UnreadTotal(ctx, me); n != 0 {
		t.Errorf("unread sau khi xóa hồ sơ = %d; muốn 0", n)
	}
}
