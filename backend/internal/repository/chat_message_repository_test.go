package repository_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestChatRepository_ListMessagesKeyset(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	repo := repository.NewChatRepository(f.DB)
	ctx := context.Background()
	th, _, _ := repo.GetOrCreateDirect(ctx, f.StaffA1.ID, f.StaffB.ID)
	other, _, _ := repo.GetOrCreateDirect(ctx, f.StaffA1.ID, f.StaffA2.ID)
	var ids []uint
	for i := range 5 {
		ids = append(ids, sendChat(t, repo, th, f.StaffA1.ID, fmt.Sprintf("tin %d", i)).ID)
	}
	sendChat(t, repo, other, f.StaffA1.ID, "thread khác")

	page1, err := repo.ListMessages(ctx, th.ID, 0, 2)
	if err != nil || len(page1) != 2 || page1[0].ID != ids[4] || page1[1].ID != ids[3] || page1[0].SenderName == "" {
		t.Fatalf("trang 1 = %+v, %v; muốn tin mới nhất trước", page1, err)
	}
	page2, err := repo.ListMessages(ctx, th.ID, page1[1].ID, 2)
	if err != nil || len(page2) != 2 || page2[0].ID != ids[2] || page2[1].ID != ids[1] {
		t.Fatalf("trang 2 = %+v, %v", page2, err)
	}
	// Tin mới chen vào giữa lúc đang cuộn không làm lệch trang tiếp theo.
	sendChat(t, repo, th, f.StaffB.ID, "tin mới")
	page3, err := repo.ListMessages(ctx, th.ID, page2[1].ID, 10)
	if err != nil || len(page3) != 1 || page3[0].ID != ids[0] {
		t.Errorf("trang 3 = %+v, %v; muốn đúng tin đầu tiên", page3, err)
	}
}

// Mốc đã đọc chỉ tăng, không vượt tin mới nhất, và tạo participant nếu chưa có.
func TestChatRepository_MarkReadIsMonotonicAndClamped(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	repo := repository.NewChatRepository(f.DB)
	ctx := context.Background()
	th, _, _ := repo.GetOrCreateApplication(ctx, f.A1.ID)
	m1 := sendChat(t, repo, th, f.StaffA2.ID, "1")
	m2 := sendChat(t, repo, th, f.StaffA2.ID, "2")
	lastRead := func() uint {
		var p models.ChatParticipant
		testutil.RequireOK(t, f.DB.Where("thread_id = ? AND staff_account_id = ?", th.ID, f.StaffA1.ID).Take(&p))
		return p.LastReadMessageID
	}
	requireNoError(t, repo.MarkRead(ctx, th.ID, f.StaffA1.ID, int64(m2.ID)))
	if got := lastRead(); got != m2.ID {
		t.Fatalf("mốc = %d; muốn %d (và participant được tạo)", got, m2.ID)
	}
	requireNoError(t, repo.MarkRead(ctx, th.ID, f.StaffA1.ID, int64(m1.ID)))
	if got := lastRead(); got != m2.ID {
		t.Errorf("mốc lùi về %d; chỉ được tăng (giữ %d)", got, m2.ID)
	}
	requireNoError(t, repo.MarkRead(ctx, th.ID, f.StaffA1.ID, 1<<40))
	if got := lastRead(); got != m2.ID {
		t.Errorf("id bịa làm mốc = %d; phải bị chặn ở tin mới nhất %d", got, m2.ID)
	}
	m3 := sendChat(t, repo, th, f.StaffA2.ID, "3")
	if n, _ := repo.UnreadTotal(ctx, scopeActor(f.StaffA1)); n != 1 {
		t.Errorf("unread sau tin mới = %d; muốn 1 (tin %d)", n, m3.ID)
	}
}

func TestChatRepository_ListContacts(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	repo := repository.NewChatRepository(f.DB)
	ctx := context.Background()
	testutil.RequireOK(t, f.DB.Model(f.StaffA2).Update("status", models.AccountLocked))
	gone := testutil.Staff(t, f.DB, "gone@dvc.local", models.RoleStaff, nil)
	testutil.RequireOK(t, f.DB.Delete(gone))

	rows, err := repo.ListContacts(ctx, f.StaffA1.ID, "", 20)
	if err != nil {
		t.Fatal(err)
	}
	// Mọi role, trừ mình, khóa, xóa: Super, MgrA, StaffB, MgrNoDept.
	if len(rows) != 4 {
		t.Fatalf("danh bạ = %+v; muốn 4 người", rows)
	}
	for _, r := range rows {
		if r.ID == f.StaffA1.ID || r.ID == f.StaffA2.ID || r.ID == gone.ID {
			t.Errorf("danh bạ chứa người không hợp lệ %+v", r)
		}
	}
	rows, _ = repo.ListContacts(ctx, f.StaffA1.ID, "  MGR-A ", 20)
	if len(rows) != 1 || rows[0].ID != f.MgrA.ID || rows[0].DepartmentName == nil || *rows[0].DepartmentName != "Phòng A" {
		t.Errorf("tìm theo email = %+v", rows)
	}
	if rows, _ = repo.ListContacts(ctx, f.StaffA1.ID, "100%", 20); len(rows) != 0 {
		t.Errorf("ký tự LIKE phải được thoát, được %+v", rows)
	}
	if rows, _ = repo.ListContacts(ctx, f.StaffA1.ID, "", 2); len(rows) != 2 {
		t.Errorf("limit 2 trả %d dòng", len(rows))
	}
}

func requireNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
