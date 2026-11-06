package jobs

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSweepOnceKeepsFilesOutsideStoragePattern(t *testing.T) {
	fx := newFixture(t)
	logs := captureLogs(t)
	old := 48 * time.Hour
	strange := []string{
		"README.md", "2026/01/orphan.pdf", "2026/01/" + hexName(1) + ".txt", "2026/01/" + hexName(1)[:31] + ".pdf",
		"2026/1/" + hexName(1) + ".pdf", "x/2026/01/" + hexName(1) + ".pdf", "2026/01/sub/" + hexName(1) + ".pdf",
		"lost+found/" + hexName(1) + ".png", "2026/01/.gitkeep",
	}
	for _, rel := range strange {
		writeFile(t, fx.root, rel, old)
	}
	orphan := "2026/01/" + hexName(7) + ".jpg"
	writeFile(t, fx.root, orphan, old)

	res, err := fx.sweeper.SweepOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range strange {
		if !exists(fx.root, rel) {
			t.Errorf("tệp lạ %s bị xóa", rel)
		}
	}
	if exists(fx.root, orphan) || res.Deleted != 1 || res.Skipped != len(strange) {
		t.Fatalf("kết quả sai: %+v", res)
	}
	if n := strings.Count(logs.String(), "không đúng mẫu tên"); n != 1 {
		t.Fatalf("log tổng kết phải ghi đúng một lần, có %d: %q", n, logs.String())
	}
}

func TestSweepOnceStopsAtMaxDeletes(t *testing.T) {
	fx := newFixture(t)
	logs := captureLogs(t)
	total := SweepMaxDeletes + 25
	for i := range total {
		writeFile(t, fx.root, "2026/01/"+hexName(1000+i)+".pdf", 48*time.Hour)
	}
	res, err := fx.sweeper.SweepOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	left := 0
	for i := range total {
		if exists(fx.root, "2026/01/"+hexName(1000+i)+".pdf") {
			left++
		}
	}
	if res.Deleted != SweepMaxDeletes || !res.Capped || left != total-SweepMaxDeletes {
		t.Fatalf("deleted=%d capped=%v left=%d: %+v", res.Deleted, res.Capped, left, res)
	}
	if !strings.Contains(logs.String(), "level=WARN") || !strings.Contains(logs.String(), "chạm trần") {
		t.Fatalf("thiếu WARN chạm trần: %q", logs.String())
	}
	// Lượt sau dọn nốt phần còn lại.
	if res, err = fx.sweeper.SweepOnce(context.Background()); err != nil || res.Deleted != total-SweepMaxDeletes || res.Capped {
		t.Fatalf("lượt sau: %+v %v", res, err)
	}
}

func TestSweepOnceFollowsSymlinkedRoot(t *testing.T) {
	fx := newFixture(t)
	rel := "2026/01/" + hexName(3) + ".pdf"
	writeFile(t, fx.root, rel, 48*time.Hour)
	link := filepath.Join(t.TempDir(), "current")
	if err := os.Symlink(fx.root, link); err != nil {
		t.Fatal(err)
	}
	res, err := NewStorageSweeper(fx.db, link).SweepOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Scanned != 1 || res.Deleted != 1 || exists(fx.root, rel) {
		t.Fatalf("root là symlink vẫn phải dọn được: %+v", res)
	}
}

func TestSweepOnceSkipsWhenRootUnresolvable(t *testing.T) {
	fx := newFixture(t)
	logs := captureLogs(t)
	missing := filepath.Join(t.TempDir(), "khong-ton-tai")
	res, err := NewStorageSweeper(fx.db, missing).SweepOnce(context.Background())
	if err != nil || res.Deleted != 0 || !res.Locked {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if !strings.Contains(logs.String(), "level=WARN") || !strings.Contains(logs.String(), "không phân giải được") {
		t.Fatalf("thiếu WARN: %q", logs.String())
	}
}

func TestUnlockDropsConnWhenLockNotHeld(t *testing.T) {
	fx := newFixture(t)
	sqlDB, err := fx.db.DB()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Không giữ khóa nên pg_advisory_unlock trả false: kết nối phải bị bỏ khỏi pool.
	unlock(ctx, conn)
	if err := conn.PingContext(ctx); !errors.Is(err, sql.ErrConnDone) {
		t.Fatalf("kết nối phải bị đóng, err = %v", err)
	}

	conn2, err := sqlDB.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn2.Close() }()
	holdLock(t, conn2)
	unlock(ctx, conn2)
	if err := conn2.PingContext(ctx); err != nil {
		t.Fatalf("nhả khóa thành công thì giữ kết nối: %v", err)
	}
}
