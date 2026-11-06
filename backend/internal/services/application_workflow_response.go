package services

import (
	"context"
	"fmt"
	"strings"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/workflow"
)

// CheckUploadResponse kiểm phạm vi / người / trạng thái (404 / 403 / 409) rồi nơi lưu tệp (503) trước khi handler đọc
// multipart: hồ sơ không được tải thì server không đệm cả body. UploadResponse kiểm lại trong transaction.
func (s *ApplicationWorkflowService) CheckUploadResponse(ctx context.Context, staff *models.StaffAccount, id uint) error {
	if _, err := s.precheck(ctx, staff, id, workflow.UploadResponse); err != nil {
		return err
	}
	if s.storage == nil {
		return apperr.Unavailable(msgNoStorage)
	}
	return nil
}

// UploadResponse thêm tài liệu phản hồi (kind response, staff_account_id = người tải) cho hồ sơ id, ghi history
// upload_response (note tùy chọn, công dân thấy); trạng thái và người giữ không đổi, không tạo thông báo. Thứ tự:
// CheckUploadResponse → note và tệp (422) → lưu tệp (sai loại 422 ở ô tệp, quá lớn 413) → transaction. Lỗi ở bước nào
// thì xóa mọi tệp đã lưu, không để rác.
func (s *ApplicationWorkflowService) UploadResponse(ctx context.Context, staff *models.StaffAccount, id uint, note string,
	parts []SubmitPart) (*dto.AdminApplicationDetailResponse, error) {
	if err := s.CheckUploadResponse(ctx, staff, id); err != nil {
		return nil, err
	}
	note = strings.TrimSpace(note)
	if err := checkSupplement(note, parts); err != nil {
		return nil, err
	}
	saved, err := saveSupplementFiles(ctx, s.storage, parts)
	if err != nil {
		return nil, err
	}
	// Lỗi lúc COMMIT (không rõ kết quả) thì giữ tệp (finishFiles): perform đặt reachedCommit khi callback của
	// transaction chạy hết; lỗi trước đó là rollback chắc chắn nên xóa tệp.
	committed, reachedCommit := false, false
	defer func() { finishFiles(ctx, s.storage, saved, "upload_response", committed, reachedCommit) }()
	detail, err := s.perform(ctx, staff, id, workflow.UploadResponse,
		func(ctx context.Context, tx *repository.ApplicationStore, app *models.Application) (*stepResult, error) {
			docs := make([]models.ApplicationDocument, len(saved))
			for i, f := range saved {
				docs[i] = models.ApplicationDocument{ApplicationID: app.ID, StaffAccountID: &staff.ID, Kind: models.DocumentResponse,
					FileName: f.stored.FileName, StoragePath: f.stored.Path, MimeType: f.stored.MimeType, SizeBytes: f.stored.Size}
			}
			if err := tx.Applications.AddDocuments(ctx, docs); err != nil {
				return nil, err
			}
			return &stepResult{reachedCommit: &reachedCommit, history: models.ApplicationHistory{Note: optionalText(note)}, log: ActivityEntry{
				Action: models.ActionApplicationUploadResponse, EntityType: models.EntityApplication, EntityID: app.ID,
				Description: fmt.Sprintf("Tải %d tài liệu phản hồi cho hồ sơ %s", len(docs), app.Code)}}, nil
		})
	if err != nil {
		return nil, err
	}
	committed = true
	return detail, nil
}
