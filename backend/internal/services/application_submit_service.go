package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/formschema"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
)

const (
	msgServiceNotAccepting = "Dịch vụ không có hoặc không nhận hồ sơ"
	msgServiceUpdated      = "Dịch vụ vừa được cập nhật, vui lòng tải lại form rồi nộp lại"
	msgSessionInvalid      = "Phiên đăng nhập không hợp lệ hoặc đã hết hạn"
	msgSubmitBusy          = "Hệ thống đang bận nên hồ sơ chưa được nộp, vui lòng thử lại sau ít phút"

	// submitTxTimeout là hạn của transaction nộp hồ sơ: chờ khóa quá lâu (vd. admin đang giữ dòng dịch vụ) thì trả 503
	// thay vì giữ kết nối DB mãi.
	submitTxTimeout = 15 * time.Second
)

// SubmitResult là hồ sơ vừa nộp.
type SubmitResult struct {
	ID          uint
	Code        string
	Status      models.StatusCode
	StatusName  string
	SubmittedAt time.Time
	// Replayed là true khi đây là hồ sơ đã tạo từ lần gửi trước với cùng Idempotency-Key (không tạo thêm).
	Replayed bool
}

// ApplicationSubmitService để công dân nộp hồ sơ dịch vụ: kiểm form động, lưu tệp, tạo hồ sơ + tài liệu + lịch sử +
// thông báo trong một transaction, rồi gửi email xác nhận sau commit.
type ApplicationSubmitService struct {
	store     *repository.ApplicationStore
	storage   storage.Storage
	activity  ActivityRecorder
	emails    NotificationDelivery
	now       func() time.Time
	txTimeout time.Duration
}

func NewApplicationSubmitService(store *repository.ApplicationStore, files storage.Storage, activity ActivityRecorder,
	emails NotificationDelivery) *ApplicationSubmitService {
	return &ApplicationSubmitService{store: store, storage: files, activity: activity, emails: orNoDelivery(emails), now: time.Now,
		txTimeout: submitTxTimeout}
}

// Submit nộp hồ sơ của citizen (công dân đang đăng nhập) cho dịch vụ serviceID. rawFormData là chuỗi JSON của form,
// serviceVersion (tùy chọn, RFC 3339) là updated_at của dịch vụ lúc công dân tải form: khác bản đang lưu → 409
// stale_update, bỏ trống thì không kiểm. parts là các ô tệp đã nhận. Thứ tự: kiểm form (422) → lưu tệp (sai loại 422,
// quá lớn 413) → transaction (quá hạn txTimeout 503). Lỗi ở bước nào sau khi đã lưu tệp thì xóa mọi tệp đã lưu, không
// để rác. idempotencyKey (UUID, rỗng = không dùng) được ghi cùng hồ sơ: gặp xung đột unique (một request cùng key vừa
// commit) thì xóa tệp và trả hồ sơ đó (Replayed). Transaction lỗi lúc COMMIT thì giữ tệp (xem finishFiles).
func (s *ApplicationSubmitService) Submit(ctx context.Context, citizen *models.Citizen, serviceID uint, rawFormData, serviceVersion,
	idempotencyKey string, parts []SubmitPart) (*SubmitResult, error) {
	row, err := s.store.Services.Find(ctx, serviceID)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && !row.IsActive) {
		return nil, apperr.NotFound(msgServiceNotAccepting)
	}
	if err != nil {
		return nil, err
	}
	svc := &row.ServiceType
	if err := checkServiceVersion(serviceVersion, svc.UpdatedAt); err != nil {
		return nil, err
	}

	var fields []formschema.Field
	if len(svc.FormFields) > 0 {
		if err := json.Unmarshal(svc.FormFields, &fields); err != nil {
			return nil, fmt.Errorf("form_fields của dịch vụ %d: %w", svc.ID, err)
		}
	}
	names := make([]string, len(parts))
	for i, p := range parts {
		names[i] = p.Name
	}
	sub, invalid := formschema.ValidateData(fields, rawFormData, names)
	if len(invalid) > 0 {
		return nil, apperr.Validation(invalid)
	}

	saved, err := s.saveFiles(ctx, sub, parts)
	if err != nil {
		return nil, err
	}
	// Chưa commit (lỗi hoặc panic) thì mọi tệp đã lưu bị xóa, trừ khi lỗi xảy ra lúc COMMIT (finishFiles).
	committed, reachedCommit := false, false
	defer func() { finishFiles(ctx, s.storage, saved, "submit", committed, reachedCommit) }()
	// Transaction không hủy theo client (ngắt kết nối giữa lúc COMMIT không được để lại hồ sơ đã commit mà tệp đã bị xóa)
	// nhưng có hạn riêng txTimeout, như ActivityLogService.Log.
	txCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.txTimeout)
	defer cancel()
	result, notice, citizenNow, err := s.create(txCtx, citizen.ID, svc, sub, saved, idempotencyKey, &reachedCommit)
	if idempotencyKey != "" && isIdempotencyConflict(err) {
		return s.replayAfterConflict(ctx, citizen.ID, idempotencyKey)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		slog.WarnContext(ctx, "transaction nộp hồ sơ quá hạn", slog.Uint64("service_type_id", uint64(svc.ID)),
			slog.Any("error", err))
		return nil, apperr.Unavailable(msgSubmitBusy)
	}
	if err != nil {
		return nil, err
	}
	committed = true

	s.activity.Log(ctx, ActivityEntry{Action: models.ActionApplicationSubmit, EntityType: models.EntityApplication,
		EntityID: result.ID, Description: fmt.Sprintf("Nộp hồ sơ %s (%s)", result.Code, svc.Name)})
	s.emails.SendAfterCommit(citizenNow, notice, result.Code)
	return result, nil
}

// checkServiceVersion so service_version công dân gửi với updated_at của dịch vụ đang lưu.
func checkServiceVersion(raw string, current time.Time) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	version, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return apperr.Invalid("service_version", "service_version phải là thời điểm RFC 3339, vd. 2026-11-02T09:00:00.123456Z")
	}
	if !sameInstant(version, current) {
		return apperr.Stale(msgServiceUpdated)
	}
	return nil
}
