package repository_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// FindThread: có → đúng thread; không có → ErrNotFound.
func TestChatRepository_FindThread(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	repo := repository.NewChatRepository(f.DB)
	ctx := context.Background()
	th, _, err := repo.GetOrCreateApplication(ctx, f.A1.ID)
	requireNoError(t, err)

	got, err := repo.FindThread(ctx, th.ID)
	if err != nil || got.ID != th.ID || got.Kind != th.Kind {
		t.Errorf("FindThread = %+v, %v; muốn thread %d", got, err, th.ID)
	}
	if _, err := repo.FindThread(ctx, th.ID+100000); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("thread không tồn tại: err = %v; muốn ErrNotFound", err)
	}
}

// IsParticipant: participant → true; người ngoài và thread không tồn tại → false (không lỗi).
func TestChatRepository_IsParticipant(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	repo := repository.NewChatRepository(f.DB)
	ctx := context.Background()
	th, _, _ := repo.GetOrCreateDirect(ctx, f.StaffA1.ID, f.StaffB.ID)
	requireNoError(t, repo.AddParticipants(ctx, th.ID, []uint{f.StaffA1.ID}))

	cases := []struct {
		name     string
		thread   uint
		staff    uint
		expected bool
	}{
		{"participant", th.ID, f.StaffA1.ID, true},
		{"không phải participant", th.ID, f.StaffB.ID, false},
		{"thread không tồn tại", th.ID + 100000, f.StaffA1.ID, false},
	}
	for _, c := range cases {
		got, err := repo.IsParticipant(ctx, c.thread, c.staff)
		if err != nil || got != c.expected {
			t.Errorf("%s: got=%v err=%v; muốn %v", c.name, got, err, c.expected)
		}
	}
}

// ParticipantIDs: đúng tập participant (AddParticipants lặp / rỗng không đổi gì); thread chưa có ai → rỗng.
func TestChatRepository_ParticipantIDs(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	repo := repository.NewChatRepository(f.DB)
	ctx := context.Background()
	th, _, _ := repo.GetOrCreateApplication(ctx, f.A1.ID)

	if ids, err := repo.ParticipantIDs(ctx, th.ID); err != nil || len(ids) != 0 {
		t.Fatalf("thread chưa có participant: %v, %v; muốn rỗng", ids, err)
	}
	requireNoError(t, repo.AddParticipants(ctx, th.ID, nil))
	requireNoError(t, repo.AddParticipants(ctx, th.ID, []uint{f.StaffB.ID, f.StaffA1.ID}))
	requireNoError(t, repo.AddParticipants(ctx, th.ID, []uint{f.StaffA1.ID, f.StaffA2.ID})) // A1 đã có: giữ nguyên

	ids, err := repo.ParticipantIDs(ctx, th.ID)
	want := []uint{f.StaffA1.ID, f.StaffA2.ID, f.StaffB.ID}
	slices.Sort(want)
	slices.Sort(ids) // không phụ thuộc thứ tự trả về
	if err != nil || !slices.Equal(ids, want) {
		t.Errorf("participants = %v, %v; muốn %v", ids, err, want)
	}
	other, _, _ := repo.GetOrCreateDirect(ctx, f.StaffA1.ID, f.StaffB.ID)
	if ids, _ := repo.ParticipantIDs(ctx, other.ID); len(ids) != 0 {
		t.Errorf("thread khác lẫn participant: %v", ids)
	}
}

// LockThread: transaction thứ hai khóa cùng thread phải chờ tới khi transaction đầu commit.
func TestChatRepository_LockThreadBlocksUntilCommit(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	ctx := context.Background()
	th, _, _ := repository.NewChatRepository(f.DB).GetOrCreateApplication(ctx, f.A1.ID)

	tx1 := f.DB.Begin()
	requireNoError(t, tx1.Error)
	defer tx1.Rollback() //nolint:errcheck // dọn dẹp khi test fail; sau Commit trả ErrTxDone
	requireNoError(t, repository.NewChatRepository(tx1).LockThread(ctx, th.ID))

	acquired := make(chan error, 1)
	go func() {
		tx2 := f.DB.Begin()
		if tx2.Error != nil {
			acquired <- tx2.Error
			return
		}
		defer tx2.Rollback() //nolint:errcheck // chỉ giữ khóa tới hết test
		acquired <- repository.NewChatRepository(tx2).LockThread(ctx, th.ID)
	}()

	select {
	case err := <-acquired:
		t.Fatalf("tx2 lấy được khóa khi tx1 chưa commit (err=%v)", err)
	case <-time.After(300 * time.Millisecond):
	}
	requireNoError(t, tx1.Commit().Error)
	select {
	case err := <-acquired:
		requireNoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("tx2 vẫn bị chặn sau khi tx1 commit")
	}
}

// LockThread với thread không tồn tại: không có dòng để khóa nhưng không lỗi (FindThread mới là chỗ trả ErrNotFound).
func TestChatRepository_LockThreadMissingThreadIsNoop(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	if err := repository.NewChatRepository(f.DB).LockThread(context.Background(), 999999); err != nil {
		t.Errorf("LockThread thread không tồn tại: %v; muốn nil", err)
	}
}
