package services_test

import (
	"os"
	"sync"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

func removeFile(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}

// Hai lần nộp bổ sung cùng lúc (double-click): cả hai qua bước kiểm đầu rồi chờ khóa dòng hồ sơ; đúng một lần thắng,
// lần kia 409, chỉ một bộ tài liệu / lịch sử và không còn tệp mồ côi của lần thua.
func TestMyApplicationSupplement_ConcurrentDoubleSubmitOnlyOneWins(t *testing.T) {
	f := newMyAppFixture(t)
	f.requireSupplement(t)

	tx := f.db.Begin()
	t.Cleanup(func() { tx.Rollback() })
	if err := tx.Raw("SELECT id FROM applications WHERE id = ? FOR UPDATE", f.app.ID).Scan(new(uint)).Error; err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- f.supplement("bổ sung", supplementParts())
		}()
	}
	waitUntilWaitingForLocks(t, f, 2)
	if err := tx.Rollback().Error; err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	close(results)

	wins, conflicts := 0, 0
	for err := range results {
		if err == nil {
			wins++
			continue
		}
		wantAppErr(t, err, 409)
		conflicts++
	}
	if wins != 1 || conflicts != 1 {
		t.Fatalf("%d lần thắng, %d lần 409; muốn 1 và 1", wins, conflicts)
	}
	var docs, histories int64
	f.db.Model(&models.ApplicationDocument{}).Where("kind = ?", models.DocumentSupplement).Count(&docs)
	f.db.Model(&models.ApplicationHistory{}).Where("action = ?", models.ActionSupplement).Count(&histories)
	if docs != 2 || histories != 1 {
		t.Errorf("%d tài liệu bổ sung, %d lịch sử; muốn 2 và 1", docs, histories)
	}
	if n := len(f.storedFiles(t)); n != 5 {
		t.Errorf("có %d tệp trong kho; muốn 5 (3 lúc nộp + 2 của lần thắng)", n)
	}
}

// waitUntilWaitingForLocks chờ đủ want truy vấn của database này đang đợi khóa (hai bên cùng đợi dòng hồ sơ: bên thứ
// hai xếp sau bên thứ nhất nên pg_blocking_pids của người giữ khóa không đếm được). Bỏ qua người đợi advisory lock:
// khi chạy cả suite, package test khác chờ advisory lock của testutil.DB (cùng database) cũng là wait_event_type
// 'Lock'; đếm cả họ thì hàm trả về trước khi goroutine của test tới được khóa dòng (test đồng thời fail ngẫu nhiên
// hoặc không còn ép được thứ tự).
func waitUntilWaitingForLocks(t *testing.T, f *myAppFixture, want int) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		var waiting int
		if err := f.db.Raw("SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() " +
			"AND wait_event_type = 'Lock' AND wait_event <> 'advisory'").Scan(&waiting).Error; err != nil {
			t.Fatal(err)
		}
		if waiting >= want {
			return
		}
	}
	t.Fatalf("hết 5 giây mà chưa đủ %d truy vấn đợi khóa", want)
}
