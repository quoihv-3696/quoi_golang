// Package jobs chứa các việc nền chạy cùng tiến trình API.
package jobs

import (
	"context"
	"log/slog"
	"time"

	"gorm.io/gorm"
)

const (
	// SweepInterval là chu kỳ dọn; lần đầu chạy sau SweepFirstDelay.
	SweepInterval   = 6 * time.Hour
	SweepFirstDelay = time.Minute
	// SweepMinAge: chỉ xóa tệp mồ côi có mtime cũ hơn mức này, tránh xóa tệp của request đang nộp.
	SweepMinAge = 24 * time.Hour

	// sweepLockKey khác lockKey của testutil (20261027) để test không tự khóa nhau.
	sweepLockKey = 20261106
	sweepBatch   = 500

	// SweepMaxDeletes là trần số tệp xóa mỗi lượt; chạm trần thì dừng xóa và ghi WARN, lượt sau dọn tiếp.
	// Chặn thảm họa khi STORAGE_DIR trỏ nhầm hoặc DB bị restore từ bản cũ.
	SweepMaxDeletes = 1000
)

// Result là tổng kết một lượt dọn. Locked=false nghĩa là instance khác đang dọn nên bỏ lượt.
type Result struct {
	Locked      bool
	Scanned     int  // tệp đã duyệt
	Deleted     int  // tệp mồ côi đã xóa (gồm cả tệp tạm)
	Skipped     int  // tệp sai mẫu tên do storage sinh ra: không bao giờ xóa
	Capped      bool // đã chạm SweepMaxDeletes nên dừng xóa
	TempDeleted int  // trong đó là tệp tạm .upload-*
	MissingRows int  // dòng tài liệu trỏ tới tệp không còn
}

// StorageSweeper dọn tệp mồ côi trong thư mục lưu trữ (không có dòng application_documents nào trỏ tới).
type StorageSweeper struct {
	db   *gorm.DB
	root string // STORAGE_DIR đã chuẩn hóa thành đường dẫn tuyệt đối, cùng thư mục với storage.LocalStorage

	// Các trường dưới đây để test tiêm giá trị.
	now        func() time.Time
	minAge     time.Duration
	firstDelay time.Duration
	interval   time.Duration
	maxDeletes int
}

func NewStorageSweeper(db *gorm.DB, root string) *StorageSweeper {
	return &StorageSweeper{db: db, root: root, now: time.Now, minAge: SweepMinAge, firstDelay: SweepFirstDelay, interval: SweepInterval, maxDeletes: SweepMaxDeletes}
}

// Run chạy tới khi ctx bị hủy: lượt đầu sau firstDelay, các lượt sau mỗi interval. Lỗi một lượt chỉ ghi log.
func (s *StorageSweeper) Run(ctx context.Context) {
	timer := time.NewTimer(s.firstDelay)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if _, err := s.SweepOnce(ctx); err != nil && ctx.Err() == nil {
			slog.Error("dọn tệp mồ côi thất bại", slog.Any("error", err))
		}
		timer.Reset(s.interval)
	}
}

// SweepOnce chạy đúng một lượt dọn. Không lấy được advisory lock thì trả Result{Locked: false}.
func (s *StorageSweeper) SweepOnce(ctx context.Context) (Result, error) {
	sqlDB, err := s.db.DB()
	if err != nil {
		return Result{}, err
	}
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = conn.Close() }()

	var locked bool
	if err := conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", sweepLockKey).Scan(&locked); err != nil {
		return Result{}, err
	}
	if !locked {
		slog.Info("bỏ lượt dọn tệp: instance khác đang dọn")
		return Result{}, nil
	}
	// Mở khóa dù ctx đã hủy. Conn.Close chỉ trả kết nối về pool (không đóng kết nối vật lý) nên khóa phiên
	// không tự nhả; unlock tự bỏ hẳn kết nối khỏi pool khi không nhả được.
	defer unlock(context.WithoutCancel(ctx), conn)

	res, err := s.sweep(ctx)
	res.Locked = true
	if err != nil {
		return res, err
	}
	slog.Info("dọn tệp mồ côi xong", slog.Int("scanned", res.Scanned), slog.Int("deleted", res.Deleted),
		slog.Int("temp_deleted", res.TempDeleted), slog.Int("skipped", res.Skipped), slog.Int("missing_rows", res.MissingRows))
	return res, nil
}
