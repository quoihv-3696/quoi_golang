package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Trong lúc một Send giữ khóa thread (LockThread), transaction khác vẫn chèn được participant của thread đó ngay (phép kiểm
// khóa ngoại chỉ cần FOR KEY SHARE, không xung đột với FOR NO KEY UPDATE). Với FOR UPDATE, insert này phải chờ → Send chèn
// cùng participant thì chờ ngược lại → deadlock.
func TestChatRepository_LockThreadDoesNotBlockParticipantInsert(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	ctx := context.Background()
	th, _, _ := repository.NewChatRepository(f.DB).GetOrCreateApplication(ctx, f.A1.ID)

	sender := f.DB.Begin()
	requireNoError(t, sender.Error)
	defer sender.Rollback() //nolint:errcheck // chỉ giữ khóa tới hết test
	requireNoError(t, repository.NewChatRepository(sender).LockThread(ctx, th.ID))

	done := make(chan error, 1)
	go func() {
		other := f.DB.Begin()
		if other.Error != nil {
			done <- other.Error
			return
		}
		if err := repository.NewChatRepository(other).AddParticipants(ctx, th.ID, []uint{f.StaffB.ID}); err != nil {
			other.Rollback()
			done <- err
			return
		}
		done <- other.Commit().Error
	}()

	select {
	case err := <-done:
		requireNoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("chèn participant bị chặn khi thread đang bị khóa để gửi tin (nguy cơ deadlock)")
	}
}
