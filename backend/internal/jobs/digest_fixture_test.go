package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
	"github.com/awesome-academy/quoi_golang/events"
)

const (
	digestBaseURL   = "http://localhost:3000"
	digestStaleDays = 3
)

// digestNow là 00:00 UTC = 07:00 giờ VN ngày 2026-11-30.
var digestNow = time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)

type digestFixture struct {
	db     *gorm.DB
	runner *DigestRunner
	mgr    *models.StaffAccount
	svc    *models.ServiceType
}

func newDigestFixture(t *testing.T) *digestFixture {
	t.Helper()
	db := testutil.DB(t)
	dept := testutil.Department(t, db, "A")
	return &digestFixture{
		db: db, runner: NewDigestRunner(db, digestBaseURL, digestStaleDays),
		mgr: testutil.Staff(t, db, "mgr@x.vn", models.RoleManager, &dept.ID),
		svc: testutil.ServiceType(t, db, "SA", dept.ID),
	}
}

// staleApp tạo hồ sơ nộp cách digestNow đúng ago.
func (f *digestFixture) staleApp(t *testing.T, ago time.Duration) *models.Application {
	t.Helper()
	a := testutil.Application(t, f.db, f.svc, nil, false)
	if err := f.db.Model(a).Update("submitted_at", digestNow.Add(-ago)).Error; err != nil {
		t.Fatal(err)
	}
	return a
}

func (f *digestFixture) count(t *testing.T, table string) int64 {
	t.Helper()
	var n int64
	if err := f.db.Table(table).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// digestEvents đọc mọi event digest.created trong outbox.
func (f *digestFixture) digestEvents(t *testing.T) []events.DigestCreated {
	t.Helper()
	var rows []models.OutboxEvent
	if err := f.db.Where("type = ?", events.TypeDigestCreated).Order("created_at, id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := make([]events.DigestCreated, 0, len(rows))
	for _, r := range rows {
		if r.Version != events.DigestCreatedVersion || r.Aggregate != "digest" {
			t.Errorf("outbox row = %+v, muốn aggregate digest, version %d", r, events.DigestCreatedVersion)
		}
		var p events.DigestCreated
		if err := json.Unmarshal(r.Payload, &p); err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
	return out
}

// failingSource bọc nguồn thật và trả lỗi ở lần gọi StaleInScope thứ failOn (1-based; 0 = không lỗi).
type failingSource struct {
	staleSource
	failOn, calls int
}

func (s *failingSource) StaleInScope(ctx context.Context, a repository.ScopeActor, cutoff time.Time, limit int) ([]repository.StaleApplication, int64, error) {
	s.calls++
	if s.calls == s.failOn {
		return nil, 0, errors.New("lỗi tiêm")
	}
	return s.staleSource.StaleInScope(ctx, a, cutoff, limit)
}
