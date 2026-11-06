package jobs

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSweepOnceDeletesOldOrphansOnly(t *testing.T) {
	fx := newFixture(t)
	old := 48 * time.Hour
	writeFile(t, fx.root, "2026/01/00000000000000000000000000000001.pdf", old)
	writeFile(t, fx.root, "2026/01/00000000000000000000000000000002.pdf", time.Hour)
	writeFile(t, fx.root, "2026/01/00000000000000000000000000000003.pdf", old)
	writeFile(t, fx.root, "2026/01/00000000000000000000000000000004.pdf", old)
	writeFile(t, fx.root, "2026/01/.upload-old", old)
	writeFile(t, fx.root, "2026/01/.upload-new", time.Hour)
	addDocument(t, fx, "2026/01/00000000000000000000000000000003.pdf", false)
	addDocument(t, fx, "2026/01/00000000000000000000000000000004.pdf", true)

	res, err := fx.sweeper.SweepOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]bool{
		"2026/01/00000000000000000000000000000001.pdf": false, "2026/01/00000000000000000000000000000002.pdf": true, "2026/01/00000000000000000000000000000003.pdf": true,
		"2026/01/00000000000000000000000000000004.pdf": true, "2026/01/.upload-old": false, "2026/01/.upload-new": true,
	} {
		if got := exists(fx.root, rel); got != want {
			t.Errorf("%s tồn tại = %v, muốn %v", rel, got, want)
		}
	}
	if !res.Locked || res.Scanned != 6 || res.Skipped != 0 || res.Deleted != 2 || res.TempDeleted != 1 || res.MissingRows != 0 {
		t.Fatalf("kết quả sai: %+v", res)
	}
}

func TestSweepOnceWarnsOnMissingFile(t *testing.T) {
	fx := newFixture(t)
	logs := captureLogs(t)
	id := addDocument(t, fx, "2026/01/00000000000000000000000000000005.pdf", false)

	res, err := fx.sweeper.SweepOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.MissingRows != 1 {
		t.Fatalf("MissingRows = %d, muốn 1", res.MissingRows)
	}
	out := logs.String()
	if !strings.Contains(out, "level=WARN") || !strings.Contains(out, "2026/01/00000000000000000000000000000005.pdf") || !strings.Contains(out, "document_id="+itoa(id)) {
		t.Fatalf("thiếu WARN dòng mất tệp: %q", out)
	}
	var n int64
	if err := fx.db.Table("application_documents").Count(&n).Error; err != nil || n != 1 {
		t.Fatalf("không được sửa DB: n=%d err=%v", n, err)
	}
}

func TestSweepOnceSkipsWhenLockHeld(t *testing.T) {
	fx := newFixture(t)
	writeFile(t, fx.root, "2026/01/"+hexName(9)+".pdf", 48*time.Hour)

	sqlDB, err := fx.db.DB()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	holdLock(t, conn)

	res, err := fx.sweeper.SweepOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Locked || !exists(fx.root, "2026/01/"+hexName(9)+".pdf") {
		t.Fatalf("bên không có khóa không được dọn: %+v", res)
	}
	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_unlock($1)", sweepLockKey); err != nil {
		t.Fatal(err)
	}
	if res, err = fx.sweeper.SweepOnce(ctx); err != nil || !res.Locked || res.Deleted != 1 {
		t.Fatalf("sau khi nhả khóa phải dọn được: %+v %v", res, err)
	}
}

func TestSweepOnceConcurrentOnlyOneRuns(t *testing.T) {
	fx := newFixture(t)
	for i := range 200 {
		writeFile(t, fx.root, "2026/01/"+hexName(100+i)+".pdf", 48*time.Hour)
	}
	var wg sync.WaitGroup
	results := make([]Result, 2)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := fx.sweeper.SweepOnce(context.Background())
			if err != nil {
				t.Error(err)
			}
			results[i] = r
		}()
	}
	wg.Wait()
	// Hai lượt có thể nối đuôi nhau nếu lượt đầu xong sớm; điều bắt buộc là không tệp nào bị xóa hai lần.
	if total := results[0].Deleted + results[1].Deleted; total != 200 {
		t.Fatalf("tổng tệp đã xóa = %d, muốn 200 (%+v)", total, results)
	}
}

func TestRunStopsOnCancelAndSweeps(t *testing.T) {
	fx := newFixture(t)
	fx.sweeper.firstDelay = 10 * time.Millisecond
	fx.sweeper.interval = 10 * time.Millisecond
	writeFile(t, fx.root, "2026/01/"+hexName(9)+".pdf", 48*time.Hour)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		fx.sweeper.Run(ctx)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for exists(fx.root, "2026/01/"+hexName(9)+".pdf") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if exists(fx.root, "2026/01/"+hexName(9)+".pdf") {
		t.Fatal("Run không dọn tệp mồ côi")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run không dừng khi ctx bị hủy")
	}
}
