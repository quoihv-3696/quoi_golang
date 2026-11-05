package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"syscall"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/csvio"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

const msgExportSuperAdminOnly = "Chỉ super admin được xuất danh mục này"

// ExportService dựng việc export CSV. Quyền và bộ lọc kiểm ngay khi dựng ExportJob (trước khi ghi byte nào, nên lỗi
// vẫn là JSON 4xx); việc ghi tệp và activity log nằm ở ExportJob.Stream.
type ExportService struct {
	apps      *repository.ApplicationRepository
	exports   *repository.ExportRepository
	activity  ActivityRecorder
	now       func() time.Time
	batchSize int
}

func NewExportService(apps *repository.ApplicationRepository, exports *repository.ExportRepository, activity ActivityRecorder) *ExportService {
	return &ExportService{apps: apps, exports: exports, activity: activity, now: time.Now, batchSize: repository.ExportBatchSize}
}

// WithBatchSize đổi số dòng mỗi lô (test dùng lô nhỏ để duyệt qua nhiều trang). n <= 0 giữ nguyên.
func (s *ExportService) WithBatchSize(n int) *ExportService {
	if n > 0 {
		s.batchSize = n
	}
	return s
}

// streamFunc ghi các dòng dữ liệu vào cw và trả lỗi nếu dừng giữa chừng; *rows là số dòng đã ghi xong và flush.
type streamFunc func(ctx context.Context, cw *csvio.Writer, rows *int) error

// ExportJob là một lần export đã qua kiểm quyền / bộ lọc, sẵn sàng stream.
type ExportJob struct {
	// Filename là tên tệp tải về: <entity>-YYYYMMDD.csv, ngày theo giờ Việt Nam.
	Filename string

	svc        *ExportService
	action     string
	entityType string
	label      string // vd. "công dân": ghép vào mô tả log
	filter     string // vd. "tab=all, status=processing"; rỗng nếu không có bộ lọc
	cols       []csvio.Column
	stream     streamFunc
}

func (s *ExportService) newJob(entity, action, entityType, label, filter string, cols []csvio.Column, stream streamFunc) *ExportJob {
	return &ExportJob{
		Filename: fmt.Sprintf("%s-%s.csv", entity, s.now().In(vietnamTime).Format("20060102")),
		svc:      s, action: action, entityType: entityType, label: label, filter: filter, cols: cols, stream: stream,
	}
}

// Stream ghi BOM, header rồi từng lô dòng vào w. Lỗi giữa chừng (DB, đứt kết nối, client hủy) trả về ngay, phần đã
// ghi giữ nguyên: response đã commit nên không thể đổi sang JSON. Activity log ghi đúng một lần bằng defer.
func (j *ExportJob) Stream(ctx context.Context, w io.Writer) (err error) {
	rows := 0
	defer func() { j.log(ctx, rows, err) }()
	cw, err := csvio.NewWriter(w, j.cols)
	if err != nil {
		return err
	}
	if err = j.stream(ctx, cw, &rows); err != nil {
		return err
	}
	cw.Flush()
	return cw.Error()
}

// log ghi số dòng và bộ lọc, không bao giờ kèm dữ liệu dòng. Dừng giữa chừng thì rows là số dòng đã đưa vào writer:
// cận trên của phần client có thể đã nhận (log truy vết dữ liệu cá nhân không được đếm thiếu), nên ghi "tối đa".
// Client tự hủy / đóng kết nối không phải lỗi server: không ghi ERROR (request logger đã ghi WARN).
func (j *ExportJob) log(ctx context.Context, rows int, err error) {
	desc := "Xuất CSV " + j.label
	if j.filter != "" {
		desc += " (" + j.filter + ")"
	}
	if err != nil {
		desc += fmt.Sprintf(": dừng giữa chừng, đã ghi tối đa %d dòng", rows)
		if !clientGone(err) {
			slog.ErrorContext(ctx, "export CSV dừng giữa chừng", slog.String("action", j.action),
				slog.Int("rows", rows), slog.Any("error", err))
		}
	} else {
		desc += fmt.Sprintf(": %d dòng", rows)
	}
	j.svc.activity.Log(ctx, ActivityEntry{Action: j.action, EntityType: j.entityType, Description: desc})
}

// streamKeyset đọc từng lô theo keyset id (fetch trả các dòng có id > after, tăng dần), đổi thành dòng CSV rồi flush
// mỗi lô. Lô ngắn hơn size là lô cuối. rows đếm từng dòng đã đưa vào writer (xem log).
func streamKeyset[T any](ctx context.Context, cw *csvio.Writer, size int, rows *int,
	fetch func(ctx context.Context, after uint, limit int) ([]T, error), id func(T) uint, toRow func(T) []string) error {
	var after uint
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		batch, err := fetch(ctx, after, size)
		if err != nil {
			return fmt.Errorf("đọc lô sau id %d: %w", after, err)
		}
		for _, r := range batch {
			if err := cw.Write(toRow(r)); err != nil {
				return err
			}
			*rows++
			after = id(r)
		}
		cw.Flush()
		if err := cw.Error(); err != nil {
			return err
		}
		if len(batch) < size {
			return nil
		}
	}
}

func requireSuperAdminExport(staff *models.StaffAccount) error {
	if staff.Role != models.RoleSuperAdmin {
		return apperr.Forbidden(msgExportSuperAdminOnly)
	}
	return nil
}

// clientGone: client hủy request hoặc đóng kết nối giữa chừng (context hủy, broken pipe, connection reset).
func clientGone(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, syscall.EPIPE) || errors.Is(err, syscall.ECONNRESET)
}
