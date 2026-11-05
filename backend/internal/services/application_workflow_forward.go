package services

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/workflow"
)

const (
	msgPickRecipient    = "Chọn người nhận"
	msgRecipientInvalid = "Người nhận không hợp lệ: cần cán bộ staff hoặc manager đang hoạt động và đã thuộc phòng ban"
	msgRecipientSelf    = "Không thể chuyển hồ sơ cho chính mình"
	msgRecipientHolder  = "Người nhận đang giữ hồ sơ này"
)

// ForwardRecipients là cán bộ staff / manager đang hoạt động, đã thuộc phòng ban, trừ chính người gọi (theo tên phòng,
// manager trước, rồi họ tên). Chỉ họ tên, vai trò, phòng; không email / SĐT.
func (s *ApplicationWorkflowService) ForwardRecipients(ctx context.Context, staff *models.StaffAccount) ([]dto.ForwardRecipient, error) {
	rows, err := s.store.Staff.ListForwardRecipients(ctx, staff.ID)
	if err != nil {
		return nil, err
	}
	out := make([]dto.ForwardRecipient, len(rows))
	for i, r := range rows {
		out[i] = dto.ForwardRecipient{ID: r.ID, FullName: r.FullName, Role: string(r.Role),
			Department: dto.NamedRef{ID: r.DepartmentID, Name: r.DepartmentName}}
	}
	return out, nil
}

// Forward chuyển hồ sơ id cho req.ToStaffAccountID: người nhận thành người đang giữ, received → processing (trạng thái
// khác giữ nguyên), người nhận thấy hồ sơ là mới. Người nhận được khóa FOR SHARE sau khóa hồ sơ (xóa / chuyển phòng cán
// bộ khóa dòng cán bộ rồi đếm hồ sơ chưa trả), nên không chuyển cho cán bộ vừa bị xóa / khóa / chuyển khỏi phòng.
func (s *ApplicationWorkflowService) Forward(ctx context.Context, staff *models.StaffAccount, id uint,
	req dto.ForwardApplicationRequest) (*dto.AdminApplicationDetailResponse, error) {
	app, err := s.precheck(ctx, staff, id, workflow.Forward)
	if err != nil {
		return nil, err
	}
	message := strings.TrimSpace(req.Message)
	fields := map[string]string{}
	switch to := req.ToStaffAccountID; {
	case to == 0:
		fields["to_staff_account_id"] = msgPickRecipient
	case to > math.MaxInt64:
		// id là bigint có dấu: số lớn hơn không thể có cán bộ nào, và pgx không mã hóa được (sẽ thành 500).
		fields["to_staff_account_id"] = msgRecipientInvalid
	case to == staff.ID:
		fields["to_staff_account_id"] = msgRecipientSelf
	case app.AssigneeID != nil && *app.AssigneeID == to:
		fields["to_staff_account_id"] = msgRecipientHolder
	}
	if msg := noteFieldError("tin nhắn", message, false); msg != "" {
		fields["message"] = msg
	}
	if len(fields) > 0 {
		return nil, apperr.Validation(fields)
	}
	return s.perform(ctx, staff, id, workflow.Forward,
		func(ctx context.Context, tx *repository.ApplicationStore, locked *models.Application) (*stepResult, error) {
			return forwardStep(ctx, tx, locked, req.ToStaffAccountID, message)
		})
}

// forwardStep là phần trong transaction (đã khóa hồ sơ): kiểm lại người nhận khác người đang giữ trên dòng đã khóa, khóa
// dòng người nhận, đổi người giữ, trạng thái (có điều kiện) và đặt lại "chưa xem".
func forwardStep(ctx context.Context, tx *repository.ApplicationStore, app *models.Application, toID uint,
	message string) (*stepResult, error) {
	if app.AssigneeID != nil && *app.AssigneeID == toID {
		return nil, apperr.Invalid("to_staff_account_id", msgRecipientHolder)
	}
	to, err := tx.Staff.LockRecipient(ctx, toID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.Invalid("to_staff_account_id", msgRecipientInvalid)
	}
	if err != nil {
		return nil, err
	}
	h := models.ApplicationHistory{RecipientID: &to.ID, Note: optionalText(message)}
	from, next := app.Status, app.Status
	if app.Status == models.StatusReceived {
		next = models.StatusProcessing
		h.FromStatus, h.ToStatus = &from, &next
	}
	// Một câu UPDATE cho trạng thái, người giữ và "chưa xem": sửa dòng hồ sơ lần thứ hai trong cùng transaction làm
	// Postgres kiểm lại mọi khóa ngoại của dòng (FOR KEY SHARE phòng ban của hồ sơ) trong lúc đang giữ khóa người nhận
	// → deadlock với xóa / sửa cán bộ, vốn khóa phòng ban (FOR UPDATE) rồi mới khóa cán bộ.
	ok, err := tx.Applications.UpdateStatusFields(ctx, app.ID, from, next,
		map[string]any{"assignee_id": to.ID, "assignee_seen_at": nil})
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperr.Conflict(msgChangedMeanwhile)
	}
	// Không ghi tin nhắn (có thể chứa thông tin cá nhân), chỉ mã hồ sơ và tên người nhận.
	return &stepResult{history: h, log: ActivityEntry{Action: models.ActionApplicationForward, EntityType: models.EntityApplication,
		EntityID: app.ID, Description: fmt.Sprintf("Chuyển hồ sơ %s cho %s", app.Code, to.FullName)}}, nil
}
