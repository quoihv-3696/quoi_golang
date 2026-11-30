package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/robfig/cron/v3"
	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

const (
	// DigestCheckSpec là lịch cố định kiểm tra lúc 10:00 giờ VN: chưa có dấu mốc của hôm nay thì ghi lỗi (chỉ có nghĩa với
	// khung mặc định 07:00–09:55 của DIGEST_CRON).
	DigestCheckSpec = "0 10 * * *"
	// digestStopTimeout là hạn chờ lượt đang chạy khi dừng scheduler.
	digestStopTimeout = 30 * time.Second
)

// DigestScheduler chạy DigestRunner theo lịch cron (giờ Việt Nam). Mọi instance đều chạy tick; một lượt duy nhất mỗi ngày
// do digest_runs bảo đảm, không do scheduler.
type DigestScheduler struct {
	cron   *cron.Cron
	runner *DigestRunner
	runs   *repository.StaleApplicationRepository
	now    func() time.Time // test tiêm đồng hồ
	ctx    context.Context
	cancel context.CancelFunc
}

// ValidateCronSpec kiểm tra biểu thức lịch (5 trường) bằng đúng parser của scheduler.
func ValidateCronSpec(spec string) error {
	_, err := cron.ParseStandard(spec)
	return err
}

// NewDigestScheduler đăng ký việc digest theo spec (DIGEST_CRON) và việc kiểm tra 10:00; chưa chạy tới khi gọi Start.
func NewDigestScheduler(db *gorm.DB, runner *DigestRunner, spec string) (*DigestScheduler, error) {
	logger := slogCronLogger{}
	c := cron.New(cron.WithLocation(models.VietnamTime),
		cron.WithChain(cron.Recover(logger), cron.SkipIfStillRunning(logger)))
	ctx, cancel := context.WithCancel(context.Background())
	s := &DigestScheduler{cron: c, runner: runner, runs: repository.NewStaleApplicationRepository(db), now: time.Now,
		ctx: ctx, cancel: cancel}
	if _, err := c.AddFunc(spec, s.tick); err != nil {
		cancel()
		return nil, fmt.Errorf("DIGEST_CRON %q: %w", spec, err)
	}
	if _, err := c.AddFunc(DigestCheckSpec, s.checkToday); err != nil {
		cancel()
		return nil, fmt.Errorf("lịch kiểm tra digest: %w", err)
	}
	return s, nil
}

// Start bắt đầu lập lịch (không chặn).
func (s *DigestScheduler) Start() { s.cron.Start() }

// Stop ngừng lập lịch và chờ lượt đang chạy xong, tối đa 30s; quá hạn thì hủy ctx để lượt đó rollback.
func (s *DigestScheduler) Stop() {
	done := s.cron.Stop().Done()
	select {
	case <-done:
	case <-time.After(digestStopTimeout):
		slog.Warn("lượt digest chưa dừng sau 30s, hủy lượt đang chạy (rollback, tick sau chạy bù)")
	}
	s.cancel()
}

// tick là một lần kích hoạt theo DIGEST_CRON: lỗi chỉ ghi log vì tick sau tự thử lại.
func (s *DigestScheduler) tick() {
	_, err := s.runner.RunDigest(s.ctx, s.now())
	switch {
	case err == nil || s.ctx.Err() != nil:
	case errors.Is(err, errDigestClaimBusy):
		slog.Warn("digest: instance khác đang chạy lượt hôm nay quá 30s, tick sau thử lại", slog.Any("error", err))
	default:
		slog.Error("digest hồ sơ tồn đọng thất bại, tick sau sẽ thử lại", slog.Any("error", err))
	}
}

// checkToday ghi lỗi (tín hiệu vận hành) khi hôm nay (VN) chưa có dấu mốc digest.
func (s *DigestScheduler) checkToday() {
	runDate := vnRunDate(s.now())
	ok, err := s.runs.RunExists(s.ctx, runDate)
	switch {
	case err != nil:
		if s.ctx.Err() == nil {
			slog.Error("không kiểm tra được digest hôm nay", slog.String("run_date", runDate), slog.Any("error", err))
		}
	case !ok:
		slog.Error("digest hồ sơ tồn đọng chưa chạy hôm nay", slog.String("run_date", runDate))
	}
}

// slogCronLogger nối logger của robfig/cron vào slog.
type slogCronLogger struct{}

func (slogCronLogger) Info(msg string, keysAndValues ...any) {
	slog.Debug("cron: "+msg, keysAndValues...)
}

func (slogCronLogger) Error(err error, msg string, keysAndValues ...any) {
	slog.Error("cron: "+msg, append([]any{slog.Any("error", err)}, keysAndValues...)...)
}
