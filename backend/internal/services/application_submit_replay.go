package services

import (
	"context"
	"errors"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// Replay trả hồ sơ công dân đã nộp với idempotencyKey, hoặc (nil, nil) khi chưa có. Handler gọi trước khi đọc body để
// lần gửi lại không phải đọc lại cả form và tệp. Gửi lại với payload khác vẫn trả hồ sơ đã tạo. Hồ sơ đó đã bị xóa mềm thì
// trả 409 (apperr.Conflict).
func (s *ApplicationSubmitService) Replay(ctx context.Context, citizenID uint, idempotencyKey string) (*SubmitResult, error) {
	app, err := s.store.Applications.FindByIdempotencyKey(ctx, citizenID, idempotencyKey)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// Unique index tính cả hồ sơ đã xóa mềm nên không thể tạo mới với key này; trả 201 sẽ dẫn công dân tới hồ sơ 404.
	if app.DeletedAt.Valid {
		return nil, apperr.Conflict("Hồ sơ gửi bằng khóa này đã bị xóa, hãy mở form mới")
	}
	name, err := s.store.Submissions.StatusName(ctx, app.Status)
	if err != nil {
		return nil, err
	}
	return &SubmitResult{ID: app.ID, Code: app.Code, Status: app.Status, StatusName: name, SubmittedAt: app.SubmittedAt,
		Replayed: true}, nil
}

// replayAfterConflict chạy khi INSERT gặp unique của Idempotency-Key: request cùng key đã commit nên tìm lại và trả hồ
// sơ đó (tệp vừa lưu được xóa bởi defer của Submit vì lần này chưa commit). Không tìm thấy (dòng bị xóa cứng giữa
// chừng) thì 409 để client thử lại.
func (s *ApplicationSubmitService) replayAfterConflict(ctx context.Context, citizenID uint, key string) (*SubmitResult, error) {
	res, err := s.Replay(context.WithoutCancel(ctx), citizenID, key)
	if err != nil {
		return nil, err
	}
	if res == nil {
		return nil, apperr.Conflict("Yêu cầu trùng Idempotency-Key đang được xử lý, vui lòng thử lại")
	}
	return res, nil
}
