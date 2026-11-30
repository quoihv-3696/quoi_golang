package jobs

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// Đếm lệch dưới số dòng (hồ sơ vào phạm vi giữa hai câu truy vấn) → Total chặn dưới bằng số dòng, consumer không coi là
// dữ liệu hỏng.
func TestBuildDigest_TotalNeverBelowItems(t *testing.T) {
	now := time.Date(2026, 11, 30, 1, 0, 0, 0, time.UTC)
	items := []repository.StaleApplication{{ID: 1, LastActivityAt: now.Add(-72 * time.Hour)},
		{ID: 2, LastActivityAt: now.Add(-96 * time.Hour)}}
	p := buildDigest("http://x", "2026-11-30", 3, now, repository.DigestManager{ID: 4}, items, 1)
	if p.Total != 2 || len(p.Items) != 2 {
		t.Fatalf("Total = %d, items = %d; muốn 2 và 2", p.Total, len(p.Items))
	}
	if p = buildDigest("http://x", "2026-11-30", 3, now, repository.DigestManager{ID: 4}, items, 70); p.Total != 70 {
		t.Fatalf("Total = %d; muốn giữ tổng thật 70", p.Total)
	}
}

// Hết statement_timeout khi chờ khóa ngày (57014) là tranh chấp bình thường; lỗi khác giữ nguyên là lỗi.
func TestClaimError_StatementTimeoutIsBusy(t *testing.T) {
	busy := claimError("2026-11-30", fmt.Errorf("insert: %w", &pgconn.PgError{Code: "57014"}))
	if !errors.Is(busy, errDigestClaimBusy) {
		t.Fatalf("57014 phải là errDigestClaimBusy: %v", busy)
	}
	other := claimError("2026-11-30", &pgconn.PgError{Code: "40P01"})
	if errors.Is(other, errDigestClaimBusy) {
		t.Fatalf("lỗi khác 57014 không được coi là tranh chấp: %v", other)
	}
}
