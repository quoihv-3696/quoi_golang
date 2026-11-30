package jobs

import (
	"context"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
	"github.com/awesome-academy/quoi_golang/events"
)

func TestRunDigest_WritesOneEventPerManager(t *testing.T) {
	f := newDigestFixture(t)
	a := f.staleApp(t, 4*24*time.Hour+2*time.Hour)
	// Manager phòng khác và staff không nhận digest; manager phòng B không có hồ sơ → không event.
	deptB := testutil.Department(t, f.db, "B")
	testutil.Staff(t, f.db, "mgr-b@x.vn", models.RoleManager, &deptB.ID)
	testutil.Staff(t, f.db, "staff@x.vn", models.RoleStaff, f.mgr.DepartmentID)

	res, err := f.runner.RunDigest(context.Background(), digestNow)
	if err != nil || !res.Ran || res.Managers != 1 || res.Items != 1 {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	got := f.digestEvents(t)
	if len(got) != 1 {
		t.Fatalf("events = %d, muốn 1", len(got))
	}
	p := got[0]
	if p.RunDate != "2026-11-30" || p.StaleDays != 3 || p.Total != 1 || p.DepartmentName != "Phòng A" ||
		p.ListURL != digestBaseURL+"/admin/applications" ||
		p.Manager != (events.DigestManager{ID: int64(f.mgr.ID), Email: f.mgr.Email, FullName: f.mgr.FullName}) ||
		len(p.Recipients) != 1 || p.Recipients[0] != (events.Recipient{Kind: events.RecipientStaff, ID: int64(f.mgr.ID)}) {
		t.Errorf("payload = %+v", p)
	}
	it := p.Items[0]
	if it.ApplicationID != int64(a.ID) || it.Code != a.Code || it.Status != "received" || it.StatusName != "Đã tiếp nhận" ||
		it.DaysStale != 4 || it.AssigneeName != "" || it.ServiceName != f.svc.Name ||
		it.URL != digestBaseURL+"/admin/applications/"+itoa(a.ID) || !it.LastActivityAt.Equal(digestNow.Add(-4*24*time.Hour-2*time.Hour)) {
		t.Errorf("item = %+v", it)
	}
	var run models.DigestRun
	if err := f.db.First(&run).Error; err != nil || run.ManagerCount != 1 || run.ItemCount != 1 ||
		run.RunDate.Format("2006-01-02") != "2026-11-30" {
		t.Fatalf("digest_runs = %+v, err = %v", run, err)
	}
}

func TestRunDigest_SecondRunSameDateDoesNothing(t *testing.T) {
	f := newDigestFixture(t)
	f.staleApp(t, 5*24*time.Hour)
	ctx := context.Background()
	if _, err := f.runner.RunDigest(ctx, digestNow); err != nil {
		t.Fatal(err)
	}
	res, err := f.runner.RunDigest(ctx, digestNow.Add(5*time.Minute))
	if err != nil || res.Ran {
		t.Fatalf("lượt hai = %+v, err = %v; muốn bỏ qua", res, err)
	}
	if n := len(f.digestEvents(t)); n != 1 {
		t.Fatalf("events = %d, muốn 1", n)
	}
	// Ngày VN kế tiếp chạy lại bình thường.
	if res, err := f.runner.RunDigest(ctx, digestNow.Add(24*time.Hour)); err != nil || !res.Ran {
		t.Fatalf("ngày sau = %+v, err = %v", res, err)
	}
	if n := len(f.digestEvents(t)); n != 2 {
		t.Fatalf("events = %d, muốn 2", n)
	}
}

func TestRunDigest_ConcurrentRunsProduceExactlyOneRun(t *testing.T) {
	f := newDigestFixture(t)
	f.staleApp(t, 5*24*time.Hour)
	var wg sync.WaitGroup
	results := make([]DigestResult, 2)
	errs := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = f.runner.RunDigest(context.Background(), digestNow)
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if results[0].Ran == results[1].Ran {
		t.Fatalf("results = %+v; muốn đúng một lượt chạy", results)
	}
	if n := len(f.digestEvents(t)); n != 1 {
		t.Fatalf("events = %d, muốn 1", n)
	}
	if n := f.count(t, "digest_runs"); n != 1 {
		t.Fatalf("digest_runs = %d, muốn 1", n)
	}
}

// Lỗi giữa lượt (sau khi đã ghi event của manager đầu) rollback tất cả: không dấu mốc, không event; tick sau chạy được.
func TestRunDigest_FailureRollsBackAndNextRunSucceeds(t *testing.T) {
	f := newDigestFixture(t)
	f.staleApp(t, 5*24*time.Hour)
	mgr2 := testutil.Staff(t, f.db, "mgr2@x.vn", models.RoleManager, f.mgr.DepartmentID)
	failing := *f.runner
	src := &failingSource{failOn: 2}
	failing.source = func(tx *gorm.DB) staleSource {
		src.staleSource = f.runner.source(tx)
		return src
	}
	if _, err := failing.RunDigest(context.Background(), digestNow); err == nil {
		t.Fatal("muốn lỗi từ nguồn tiêm")
	}
	if src.calls != 2 {
		t.Fatalf("calls = %d, muốn 2 (manager đầu đã ghi event trước khi lỗi)", src.calls)
	}
	if f.count(t, "digest_runs") != 0 || f.count(t, "outbox_events") != 0 {
		t.Fatal("lượt lỗi phải rollback dấu mốc và event")
	}
	res, err := f.runner.RunDigest(context.Background(), digestNow.Add(5*time.Minute))
	if err != nil || !res.Ran || res.Managers != 2 {
		t.Fatalf("lượt sau = %+v, err = %v; muốn chạy đủ cho cả 2 manager (%d)", res, err, mgr2.ID)
	}
	if n := len(f.digestEvents(t)); n != 2 {
		t.Fatalf("events = %d, muốn 2", n)
	}
}

func TestRunDigest_NoStaleRecordsRunWithoutEvents(t *testing.T) {
	f := newDigestFixture(t)
	f.staleApp(t, 2*24*time.Hour) // chưa đủ 3 ngày
	res, err := f.runner.RunDigest(context.Background(), digestNow)
	if err != nil || !res.Ran || res.Managers != 0 || res.Items != 0 {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	if f.count(t, "digest_runs") != 1 || f.count(t, "outbox_events") != 0 {
		t.Fatal("muốn có dấu mốc nhưng không có event")
	}
}

func TestRunDigest_CapsItemsButKeepsTotal(t *testing.T) {
	f := newDigestFixture(t)
	oldest := f.staleApp(t, 30*24*time.Hour)
	for range events.DigestMaxItems + 4 {
		f.staleApp(t, 5*24*time.Hour)
	}
	if _, err := f.runner.RunDigest(context.Background(), digestNow); err != nil {
		t.Fatal(err)
	}
	got := f.digestEvents(t)
	if len(got) != 1 || len(got[0].Items) != events.DigestMaxItems || got[0].Total != events.DigestMaxItems+5 {
		t.Fatalf("events = %d, items = %d, total = %d", len(got), len(got[0].Items), got[0].Total)
	}
	if got[0].Items[0].ApplicationID != int64(oldest.ID) || got[0].Items[0].DaysStale != 30 {
		t.Errorf("dòng đầu = %+v; muốn hồ sơ cũ nhất", got[0].Items[0])
	}
	var run models.DigestRun
	if err := f.db.First(&run).Error; err != nil || run.ItemCount != events.DigestMaxItems+5 {
		t.Fatalf("run = %+v, err = %v; item_count phải là tổng", run, err)
	}
}

func TestVNRunDate(t *testing.T) {
	cases := []struct {
		now  time.Time
		want string
	}{
		{time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), "2026-11-30"},   // 07:00 VN
		{time.Date(2026, 11, 29, 17, 0, 0, 0, time.UTC), "2026-11-30"},  // 00:00 VN
		{time.Date(2026, 11, 29, 16, 59, 0, 0, time.UTC), "2026-11-29"}, // 23:59 VN
		{time.Date(2026, 11, 30, 3, 0, 0, 0, models.VietnamTime), "2026-11-30"},
	}
	for _, c := range cases {
		if got := vnRunDate(c.now); got != c.want {
			t.Errorf("vnRunDate(%v) = %s, muốn %s", c.now, got, c.want)
		}
	}
}
