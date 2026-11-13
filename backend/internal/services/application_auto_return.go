package services

import (
	"context"
	"fmt"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// autoReturnKind là lý do trả kết quả tự động: ghi chú trong history và mẫu mô tả activity log (%s = mã hồ sơ).
type autoReturnKind struct {
	note      string
	logFormat string
}

var (
	// autoReturnEmailed: email kết quả đã gửi cho công dân thành công.
	autoReturnEmailed = autoReturnKind{
		note:      "Tự động trả kết quả sau khi gửi email cho công dân",
		logFormat: "Tự động trả kết quả hồ sơ %s sau khi gửi email cho công dân",
	}
	// autoReturnNoEmail: công dân không nhận email nên thông báo trong ứng dụng là đủ, trả ngay lúc quyết định.
	autoReturnNoEmail = autoReturnKind{
		note:      "Tự động trả kết quả (công dân không nhận email)",
		logFormat: "Tự động trả kết quả hồ sơ %s (công dân không nhận email)",
	}
)

// resultStatusOf là nguồn duy nhất cho "thông báo nào là kết quả": loại thông báo → trạng thái cuối tương ứng.
// Thông báo khác (đã nhận, yêu cầu bổ sung) không bao giờ dẫn tới trả kết quả.
func resultStatusOf(t models.NotificationType) (models.StatusCode, bool) {
	switch t {
	case models.NotificationApproved:
		return models.StatusApproved, true
	case models.NotificationRejected:
		return models.StatusRejected, true
	}
	return "", false
}

// recordAutoReturn ghi history trả kết quả tự động (người thao tác = cán bộ đã quyết định, CHECK
// chk_application_histories_actor bắt buộc có cán bộ) và dựng activity log cho nơi gọi ghi sau commit. KHÔNG ghi
// returned_at: nơi gọi tự ghi (gộp vào UPDATE quyết định, hoặc MarkReturned của worker) để mỗi dòng hồ sơ chỉ ghi
// một lần mỗi transaction (D52). actor nil = cán bộ trong ctx của request.
func recordAutoReturn(ctx context.Context, tx *repository.ApplicationStore, app *models.Application, deciderID uint,
	kind autoReturnKind, actor *ActivityActor) (ActivityEntry, error) {
	h := models.ApplicationHistory{ApplicationID: app.ID, StaffAccountID: &deciderID, Action: models.ActionReturnResult,
		Note: optionalText(kind.note)}
	if err := tx.Submissions.AddHistory(ctx, &h); err != nil {
		return ActivityEntry{}, err
	}
	return ActivityEntry{Action: models.ActionApplicationReturnResult, EntityType: models.EntityApplication,
		EntityID: app.ID, Description: fmt.Sprintf(kind.logFormat, app.Code), Actor: actor}, nil
}

// decide là changeStatus cho duyệt / từ chối: đọc công dân trong transaction, và khi tự trả được bật mà công dân sẽ
// không nhận email (D1) thì gộp returned_at vào chính câu UPDATE của quyết định. perform dùng lại công dân đã đọc nên
// quyết định D1 và việc xếp hàng email dựa trên cùng một bản ghi.
func (s *ApplicationWorkflowService) decide(ctx context.Context, tx *repository.ApplicationStore, app *models.Application,
	to models.StatusCode, fields map[string]any, note string, notice noticeSpec, logAction, logFormat string) (*stepResult, error) {
	citizen, err := tx.Citizens.FindByID(ctx, app.CitizenID)
	if err != nil {
		return nil, err
	}
	auto := s.emails.AutoReturnEnabled() && !s.emails.WillEmail(citizen)
	if auto {
		fields["returned_at"] = s.now()
	}
	res, err := changeStatus(ctx, tx, app, to, fields, note, notice, logAction, logFormat)
	if err != nil {
		return nil, err
	}
	res.citizen = citizen
	if auto {
		res.autoReturn = &autoReturnNoEmail
	}
	return res, nil
}
