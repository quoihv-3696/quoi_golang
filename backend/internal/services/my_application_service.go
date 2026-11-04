package services

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"regexp"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
)

const (
	msgApplicationNotFound = "Không có hồ sơ này"
	msgDocumentNotFound    = "Không có hồ sơ hoặc tài liệu này"
	msgFileGone            = "Tệp không còn trên máy chủ"
	msgNoStorage           = "Chưa cấu hình nơi lưu tệp đính kèm"
	msgNotSupplementState  = "Hồ sơ không ở trạng thái yêu cầu bổ sung"
	msgSupplementBusy      = "Hệ thống đang bận nên hồ sơ chưa được bổ sung, vui lòng thử lại sau ít phút"
)

// MyApplicationService để công dân xem hồ sơ của mình, tải tài liệu và nộp bổ sung (route /me/applications*). Mọi truy
// vấn theo citizenID của token: hồ sơ của người khác và hồ sơ không có đều là 404, không lộ sự tồn tại.
type MyApplicationService struct {
	store *repository.ApplicationStore
	// storage nil khi server chưa cấu hình nơi lưu tệp: xem danh sách / chi tiết vẫn chạy, tải tệp và nộp bổ sung trả 503.
	storage   storage.Storage
	activity  ActivityRecorder
	txTimeout time.Duration
}

func NewMyApplicationService(store *repository.ApplicationStore, files storage.Storage, activity ActivityRecorder) *MyApplicationService {
	return &MyApplicationService{store: store, storage: files, activity: activity, txTimeout: submitTxTimeout}
}

// applicationCodePattern là dạng mã hồ sơ HS-YYYYMMDD-000123 (số thứ tự từ 6 chữ số). Mã sai dạng (kể cả có NUL / ký tự
// điều khiển mà PostgreSQL từ chối) coi như không có hồ sơ: 404 trước khi truy vấn.
var applicationCodePattern = regexp.MustCompile(`^HS-\d{8}-\d{6,}$`)

// List trả một trang hồ sơ của công dân (mới nộp trước), lọc theo status nếu khác rỗng (sai giá trị → 422 ở "status").
func (s *MyApplicationService) List(ctx context.Context, citizenID uint, status string, p pagination.Page) ([]repository.ApplicationRow, int64, error) {
	code := models.StatusCode(status)
	if status != "" && !validStatus(code) {
		return nil, 0, apperr.Invalid("status", "Trạng thái phải là received, processing, supplement_required, approved hoặc rejected")
	}
	return s.store.Applications.ListByCitizen(ctx, citizenID, code, p)
}

func validStatus(code models.StatusCode) bool {
	switch code {
	case models.StatusReceived, models.StatusProcessing, models.StatusSupplementRequired, models.StatusApproved, models.StatusRejected:
		return true
	}
	return false
}

// Get trả chi tiết hồ sơ của công dân theo mã.
func (s *MyApplicationService) Get(ctx context.Context, citizenID uint, code string) (*dto.MyApplicationDetailResponse, error) {
	if !applicationCodePattern.MatchString(code) {
		return nil, apperr.NotFound(msgApplicationNotFound)
	}
	d, err := s.store.Applications.FindOwnDetail(ctx, citizenID, code)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.NotFound(msgApplicationNotFound)
	}
	if err != nil {
		return nil, err
	}
	detail, err := newMyApplicationDetail(d, citizenID)
	if err != nil {
		return nil, err
	}
	return &detail, nil
}

// DocumentFile là tài liệu đã kiểm quyền kèm nội dung đang mở; người gọi phải đóng Body.
type DocumentFile struct {
	Document models.ApplicationDocument
	Body     io.ReadCloser
}

// Document mở tệp của tài liệu docID thuộc hồ sơ code của công dân; sai hồ sơ / sai chủ / không có → 404.
func (s *MyApplicationService) Document(ctx context.Context, citizenID uint, code string, docID uint) (*DocumentFile, error) {
	if !applicationCodePattern.MatchString(code) {
		return nil, apperr.NotFound(msgDocumentNotFound)
	}
	doc, err := s.store.Applications.FindOwnDocument(ctx, citizenID, code, docID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.NotFound(msgDocumentNotFound)
	}
	if err != nil {
		return nil, err
	}
	return openStoredDocument(ctx, s.storage, doc)
}

// openStoredDocument mở tệp của tài liệu đã kiểm quyền: chưa cấu hình nơi lưu → 503, tệp mất khỏi kho → 404 (và ghi log).
func openStoredDocument(ctx context.Context, files storage.Storage, doc *models.ApplicationDocument) (*DocumentFile, error) {
	if files == nil {
		return nil, apperr.Unavailable(msgNoStorage)
	}
	body, err := files.Open(doc.StoragePath)
	if errors.Is(err, fs.ErrNotExist) {
		slog.ErrorContext(ctx, "tệp của tài liệu không còn trong kho lưu trữ", slog.Uint64("document_id", uint64(doc.ID)),
			slog.String("path", doc.StoragePath))
		return nil, apperr.NotFound(msgFileGone)
	}
	if err != nil {
		return nil, err
	}
	return &DocumentFile{Document: *doc, Body: body}, nil
}
