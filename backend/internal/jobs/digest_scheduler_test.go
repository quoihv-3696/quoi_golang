package jobs

import (
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

func newScheduler(t *testing.T, f *digestFixture, now time.Time) *DigestScheduler {
	t.Helper()
	s, err := NewDigestScheduler(f.db, f.runner, "*/5 7-9 * * *")
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return now }
	t.Cleanup(s.Stop)
	return s
}

// Tick lúc 18:00 UTC ngày 29 = 01:00 VN ngày 30: run_date phải là ngày VN, không phải ngày UTC.
func TestDigestScheduler_TickUsesVietnamDate(t *testing.T) {
	f := newDigestFixture(t)
	f.staleApp(t, 5*24*time.Hour)
	s := newScheduler(t, f, time.Date(2026, 11, 29, 18, 0, 0, 0, time.UTC))
	s.tick()
	var run models.DigestRun
	if err := f.db.First(&run).Error; err != nil || run.RunDate.Format("2006-01-02") != "2026-11-30" {
		t.Fatalf("run = %+v, err = %v; muốn run_date 2026-11-30", run, err)
	}
	if got := f.digestEvents(t); len(got) != 1 || got[0].RunDate != "2026-11-30" {
		t.Fatalf("events = %+v", got)
	}
}

func TestDigestScheduler_TickErrorIsLoggedNotPanicked(t *testing.T) {
	f := newDigestFixture(t)
	logs := captureLogs(t)
	s := newScheduler(t, f, digestNow)
	f.staleApp(t, 5*24*time.Hour)
	real := f.runner.source
	f.runner.source = func(tx *gorm.DB) staleSource { return &failingSource{staleSource: real(tx), failOn: 1} }
	s.tick()
	if out := logs.String(); !strings.Contains(out, "level=ERROR") || !strings.Contains(out, "digest") {
		t.Errorf("log = %q, muốn ERROR về digest", out)
	}
	if f.count(t, "digest_runs") != 0 {
		t.Error("tick lỗi phải để lại không dấu mốc")
	}
}

func TestDigestScheduler_CheckTodayLogsErrorOnlyWhenMissing(t *testing.T) {
	f := newDigestFixture(t)
	logs := captureLogs(t)
	s := newScheduler(t, f, time.Date(2026, 11, 30, 3, 0, 0, 0, time.UTC)) // 10:00 VN
	s.checkToday()
	if out := logs.String(); !strings.Contains(out, "level=ERROR") || !strings.Contains(out, "2026-11-30") {
		t.Fatalf("log = %q, muốn ERROR vì chưa có dấu mốc", out)
	}
	logs2 := captureLogs(t)
	if _, err := f.runner.RunDigest(s.ctx, digestNow); err != nil {
		t.Fatal(err)
	}
	s.checkToday()
	if out := logs2.String(); strings.Contains(out, "level=ERROR") {
		t.Errorf("đã có dấu mốc nhưng log = %q", out)
	}
}

func TestNewDigestScheduler_RejectsInvalidSpec(t *testing.T) {
	f := newDigestFixture(t)
	if _, err := NewDigestScheduler(f.db, f.runner, "không phải cron"); err == nil || !strings.Contains(err.Error(), "DIGEST_CRON") {
		t.Fatalf("err = %v", err)
	}
	if err := ValidateCronSpec(DigestCheckSpec); err != nil {
		t.Fatal(err)
	}
}

func TestDigestScheduler_StartStop(t *testing.T) {
	f := newDigestFixture(t)
	s := newScheduler(t, f, digestNow)
	s.Start()
	done := make(chan struct{})
	go func() { s.Stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Stop không trả về")
	}
}
