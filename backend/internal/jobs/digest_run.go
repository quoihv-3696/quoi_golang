package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/events"
)

// digestStatementTimeout chặn câu truy vấn treo giữ dòng digest_runs mãi: hết hạn thì rollback và tick sau thử lại.
const digestStatementTimeout = "30s"

// errDigestClaimBusy: hết statement_timeout khi đang chờ khóa dòng digest_runs, tức một instance khác giữ lượt của ngày này
// quá lâu. Là tranh chấp bình thường (tick sau thử lại), không phải lỗi hệ thống.
var errDigestClaimBusy = errors.New("lượt digest khác đang giữ ngày này")

// claimError phân loại lỗi khi giữ ngày: SQLSTATE 57014 (query_canceled do statement_timeout) → errDigestClaimBusy.
func claimError(runDate string, err error) error {
	if pgErr := (*pgconn.PgError)(nil); errors.As(err, &pgErr) && pgErr.Code == "57014" {
		return fmt.Errorf("giữ ngày %s: %w: %w", runDate, errDigestClaimBusy, err)
	}
	return fmt.Errorf("giữ ngày %s: %w", runDate, err)
}

// staleSource là phần đọc của lượt digest (manager + hồ sơ tồn đọng); tách interface để test tiêm lỗi.
type staleSource interface {
	ListDigestManagers(ctx context.Context) ([]repository.DigestManager, error)
	StaleInScope(ctx context.Context, actor repository.ScopeActor, cutoff time.Time, limit int) ([]repository.StaleApplication, int64, error)
}

// DigestResult là tổng kết một lượt. Ran=false: ngày này đã có lượt khác chạy (hoặc đang chạy rồi commit) nên bỏ.
type DigestResult struct {
	Ran      bool
	Managers int
	Items    int
}

// DigestRunner gửi mỗi manager một digest hồ sơ tồn đọng trong phạm vi của họ, đúng một lần mỗi ngày (giờ Việt Nam).
type DigestRunner struct {
	db        *gorm.DB
	baseURL   string // APP_BASE_URL, không có "/" cuối
	staleDays int

	// source dựng nguồn đọc gắn vào transaction của lượt; test thay để tiêm lỗi.
	source func(tx *gorm.DB) staleSource
}

func NewDigestRunner(db *gorm.DB, appBaseURL string, staleDays int) *DigestRunner {
	return &DigestRunner{db: db, baseURL: appBaseURL, staleDays: staleDays,
		source: func(tx *gorm.DB) staleSource { return repository.NewStaleApplicationRepository(tx) }}
}

// RunDigest chạy một lượt cho ngày VN của now. Cả lượt (dấu mốc + mọi event outbox) nằm trong một transaction: lỗi bất kỳ
// thì rollback, không còn dấu mốc và tick sau chạy bù. Hai instance cùng tick: bên sau chờ khóa dòng digest_runs, bên
// trước commit thì bên sau thấy 0 dòng và bỏ, bên trước rollback thì bên sau chạy tiếp.
func (r *DigestRunner) RunDigest(ctx context.Context, now time.Time) (DigestResult, error) {
	runDate := vnRunDate(now)
	cutoff := now.Add(-time.Duration(r.staleDays) * 24 * time.Hour)
	var res DigestResult
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		runs := repository.NewStaleApplicationRepository(tx)
		if err := runs.SetStatementTimeout(ctx, digestStatementTimeout); err != nil {
			return fmt.Errorf("đặt statement_timeout: %w", err)
		}
		claimed, err := runs.ClaimRun(ctx, runDate)
		if err != nil {
			return claimError(runDate, err)
		}
		if !claimed {
			return nil
		}
		res, err = r.collect(ctx, tx, runDate, now, cutoff)
		if err != nil {
			return err
		}
		return runs.FinishRun(ctx, runDate, res.Managers, res.Items)
	})
	if err != nil {
		return DigestResult{}, err
	}
	if res.Ran {
		slog.Info("digest hồ sơ tồn đọng xong", slog.String("run_date", runDate), slog.Int("managers", res.Managers),
			slog.Int("items", res.Items))
	}
	return res, nil
}

// collect ghi một event digest.created cho mỗi manager có hồ sơ tồn đọng.
func (r *DigestRunner) collect(ctx context.Context, tx *gorm.DB, runDate string, now, cutoff time.Time) (DigestResult, error) {
	res := DigestResult{Ran: true}
	src, outbox := r.source(tx), repository.NewOutboxRepository(tx)
	managers, err := src.ListDigestManagers(ctx)
	if err != nil {
		return res, fmt.Errorf("liệt kê manager: %w", err)
	}
	for _, m := range managers {
		dept := m.DepartmentID
		actor := repository.ScopeActor{ID: m.ID, Role: models.RoleManager, DepartmentID: &dept}
		items, total, err := src.StaleInScope(ctx, actor, cutoff, events.DigestMaxItems)
		if err != nil {
			return res, fmt.Errorf("hồ sơ tồn đọng của manager %d: %w", m.ID, err)
		}
		if total == 0 {
			continue
		}
		payload := buildDigest(r.baseURL, runDate, r.staleDays, now, m, items, total)
		if err := addDigestEvent(ctx, outbox, payload); err != nil {
			return res, fmt.Errorf("ghi event digest manager %d: %w", m.ID, err)
		}
		res.Managers++
		res.Items += int(total)
	}
	return res, nil
}
