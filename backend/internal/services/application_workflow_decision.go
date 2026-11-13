package services

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/workflow"
)

// RequestSupplement yêu cầu công dân bổ sung hồ sơ id (note bắt buộc, gửi công dân): hồ sơ sang "yêu cầu bổ sung",
// thông báo + email.
func (s *ApplicationWorkflowService) RequestSupplement(ctx context.Context, staff *models.StaffAccount, id uint,
	note string) (*dto.AdminApplicationDetailResponse, error) {
	note = strings.TrimSpace(note)
	return s.noteOnly(ctx, staff, id, workflow.RequestSupplement, "note", "nội dung cần bổ sung", note, true,
		func(ctx context.Context, tx *repository.ApplicationStore, app *models.Application) (*stepResult, error) {
			return changeStatus(ctx, tx, app, models.StatusSupplementRequired, nil, note,
				noticeSpec{models.NotificationSupplementRequired, supplementRequiredNotice},
				models.ActionApplicationRequestSupplement, "Yêu cầu bổ sung hồ sơ %s")
		})
}

// Reject từ chối hồ sơ id (reason bắt buộc, gửi công dân): rejected, rejection_reason, decided_at, thông báo + email.
func (s *ApplicationWorkflowService) Reject(ctx context.Context, staff *models.StaffAccount, id uint,
	reason string) (*dto.AdminApplicationDetailResponse, error) {
	reason = strings.TrimSpace(reason)
	return s.noteOnly(ctx, staff, id, workflow.Reject, "reason", "lý do từ chối", reason, true,
		func(ctx context.Context, tx *repository.ApplicationStore, app *models.Application) (*stepResult, error) {
			return s.decide(ctx, tx, app, models.StatusRejected,
				map[string]any{"rejection_reason": reason, "decided_at": s.now()}, reason,
				noticeSpec{models.NotificationRejected, rejectedNotice}, models.ActionApplicationReject, "Từ chối hồ sơ %s")
		})
}

// Approve duyệt hồ sơ id (note tùy chọn → result_note, rỗng → NULL): approved, decided_at, thông báo + email.
func (s *ApplicationWorkflowService) Approve(ctx context.Context, staff *models.StaffAccount, id uint,
	note string) (*dto.AdminApplicationDetailResponse, error) {
	note = strings.TrimSpace(note)
	return s.noteOnly(ctx, staff, id, workflow.Approve, "note", "ghi chú kết quả", note, false,
		func(ctx context.Context, tx *repository.ApplicationStore, app *models.Application) (*stepResult, error) {
			return s.decide(ctx, tx, app, models.StatusApproved,
				map[string]any{"result_note": optionalText(note), "decided_at": s.now()}, note,
				noticeSpec{models.NotificationApproved, approvedNotice}, models.ActionApplicationApprove, "Duyệt hồ sơ %s")
		})
}

// ReturnResult trả kết quả bằng tay, đóng hồ sơ id: ghi returned_at, trạng thái giữ nguyên, không tạo thông báo.
// Là đường dự phòng: thường hồ sơ đã được tự trả (email kết quả gửi xong, hoặc công dân không nhận email), nút này
// dùng khi email lỗi / hàng đợi đầy / worker không ghi được.
func (s *ApplicationWorkflowService) ReturnResult(ctx context.Context, staff *models.StaffAccount, id uint,
	note string) (*dto.AdminApplicationDetailResponse, error) {
	note = strings.TrimSpace(note)
	return s.noteOnly(ctx, staff, id, workflow.ReturnResult, "note", "ghi chú", note, false,
		func(ctx context.Context, tx *repository.ApplicationStore, app *models.Application) (*stepResult, error) {
			ok, err := tx.Applications.MarkReturned(ctx, app.ID, s.now())
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, apperr.Conflict(msgChangedMeanwhile)
			}
			return &stepResult{history: models.ApplicationHistory{Note: optionalText(note)}, log: ActivityEntry{
				Action: models.ActionApplicationReturnResult, EntityType: models.EntityApplication, EntityID: app.ID,
				Description: fmt.Sprintf("Trả kết quả hồ sơ %s", app.Code)}}, nil
		})
}

// changeStatus đổi trạng thái hồ sơ đã khóa sang to (có điều kiện theo trạng thái đã khóa: trượt = 409) kèm các cột
// fields, dựng history (from / to, note), thông báo và activity log (chỉ mã hồ sơ, không ghi nội dung ghi chú).
func changeStatus(ctx context.Context, tx *repository.ApplicationStore, app *models.Application, to models.StatusCode,
	fields map[string]any, note string, notice noticeSpec, logAction, logFormat string) (*stepResult, error) {
	ok, err := tx.Applications.UpdateStatusFields(ctx, app.ID, app.Status, to, fields)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperr.Conflict(msgChangedMeanwhile)
	}
	from := app.Status
	return &stepResult{history: models.ApplicationHistory{FromStatus: &from, ToStatus: &to, Note: optionalText(note)},
		notice: &notice, log: ActivityEntry{Action: logAction, EntityType: models.EntityApplication, EntityID: app.ID,
			Description: fmt.Sprintf(logFormat, app.Code)}}, nil
}

// optionalText là con trỏ tới text, hoặc nil khi rỗng (cột nullable không lưu chuỗi rỗng).
func optionalText(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// noteFieldError kiểm ghi chú đã trim: ký tự hợp lệ, tối đa maxWorkflowNoteLen; required thì không được rỗng. Trả
// thông báo lỗi hoặc "" nếu hợp lệ.
func noteFieldError(label, note string, required bool) string {
	switch {
	case required && note == "":
		return "Nhập " + label
	case !validText(note):
		return "Nội dung chứa ký tự không hợp lệ"
	case utf8.RuneCountInString(note) > maxWorkflowNoteLen:
		return fmt.Sprintf("Nội dung tối đa %d ký tự", maxWorkflowNoteLen)
	}
	return ""
}

// noteOnly dựng thao tác chỉ có ghi chú (yêu cầu bổ sung / từ chối / duyệt / trả kết quả): kiểm body (note đã trim) sau
// khi qua cổng precheck rồi chạy perform. field là khóa lỗi 422 (note / reason).
func (s *ApplicationWorkflowService) noteOnly(ctx context.Context, staff *models.StaffAccount, id uint, action workflow.Action,
	field, label, note string, required bool, fn step) (*dto.AdminApplicationDetailResponse, error) {
	if _, err := s.precheck(ctx, staff, id, action); err != nil {
		return nil, err
	}
	if msg := noteFieldError(label, note, required); msg != "" {
		return nil, apperr.Invalid(field, msg)
	}
	return s.perform(ctx, staff, id, action, fn)
}
