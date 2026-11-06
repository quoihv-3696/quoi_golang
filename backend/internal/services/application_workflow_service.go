package services

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
	"github.com/awesome-academy/quoi_golang/backend/internal/workflow"
)

const (
	msgChangedMeanwhile = "Hồ sơ vừa được cập nhật, vui lòng tải lại"
	msgWorkflowBusy     = "Hệ thống đang bận nên thao tác chưa được thực hiện, vui lòng thử lại sau ít phút"
	msgNotAllowedAction = "Bạn không được thực hiện thao tác này trên hồ sơ"
	msgWrongStateAction = "Trạng thái hồ sơ không cho phép thao tác này"

	// maxWorkflowNoteLen là số ký tự tối đa của ghi chú / lý do / tin nhắn của một thao tác.
	maxWorkflowNoteLen = maxSupplementNoteLen
)

// ApplicationWorkflowService là các thao tác xử lý hồ sơ của cán bộ (docs/database-erd.md mục 4). Ai được làm gì ở
// trạng thái nào hỏi internal/workflow. Thứ tự lỗi: ngoài phạm vi 404 → sai người 403 → sai trạng thái 409 → body 422.
// Mỗi thao tác chạy trong một transaction khóa dòng hồ sơ trước (rồi mới tới cán bộ nhận), hỏi lại workflow trên dòng
// đã khóa (trượt = có người vừa đổi hồ sơ → 409), ghi history, thông báo, đọc chi tiết mới; email và activity log sau
// commit.
type ApplicationWorkflowService struct {
	store *repository.ApplicationStore
	// storage nil khi chưa cấu hình nơi lưu tệp: tải tài liệu phản hồi trả 503, các thao tác khác vẫn chạy.
	storage   storage.Storage
	activity  ActivityRecorder
	emails    *NotificationEmailer
	now       func() time.Time
	txTimeout time.Duration
}

func NewApplicationWorkflowService(store *repository.ApplicationStore, files storage.Storage, activity ActivityRecorder,
	emails *NotificationEmailer) *ApplicationWorkflowService {
	return &ApplicationWorkflowService{store: store, storage: files, activity: activity, emails: emails, now: time.Now,
		txTimeout: submitTxTimeout}
}

// noticeSpec là thông báo gửi công dân kèm thao tác; nội dung dựng bằng template phase 13 từ tên dịch vụ, mã hồ sơ và
// ghi chú của thao tác.
type noticeSpec struct {
	typ   models.NotificationType
	build func(serviceName, code, note string) (title, body string)
}

// stepResult là kết quả phần riêng của từng thao tác trong transaction: dòng history (perform điền hồ sơ và người thao
// tác), thông báo (nếu có) và dòng activity log ghi sau commit.
type stepResult struct {
	history models.ApplicationHistory
	notice  *noticeSpec
	log     ActivityEntry
	// reachedCommit (tùy chọn) được đặt true khi callback của transaction chạy hết, ngay trước COMMIT: lỗi sau đó là
	// lỗi lúc COMMIT (không rõ kết quả) nên nơi gọi giữ tệp đã lưu thay vì xóa.
	reachedCommit *bool
}

// markReachedCommit đánh dấu callback của transaction đã chạy hết (xem stepResult.reachedCommit).
func (r *stepResult) markReachedCommit() {
	if r.reachedCommit != nil {
		*r.reachedCommit = true
	}
}

// step là phần riêng của một thao tác, chạy sau khi perform đã khóa dòng hồ sơ và hỏi lại workflow.
type step func(ctx context.Context, tx *repository.ApplicationStore, app *models.Application) (*stepResult, error)

func workflowActor(staff *models.StaffAccount) workflow.Actor {
	return workflow.StaffActor(staff.ID, staff.Role, staff.DepartmentID)
}

func workflowState(app *models.Application, holderDepartmentID *uint) workflow.State {
	return workflow.State{Status: app.Status, AssigneeID: app.AssigneeID, AssigneeDepartmentID: holderDepartmentID,
		DepartmentID: app.DepartmentID, CitizenID: app.CitizenID, Returned: app.ReturnedAt != nil}
}

// holderDepartment đọc phòng hiện tại của người đang giữ hồ sơ (nil khi chưa giao).
func holderDepartment(ctx context.Context, tx *repository.ApplicationStore, app *models.Application) (*uint, error) {
	if app.AssigneeID == nil {
		return nil, nil
	}
	return tx.Staff.DepartmentIDOf(ctx, *app.AssigneeID)
}

// precheck là cổng sớm ngoài transaction: ngoài phạm vi / không có / đã xóa → 404, sai người → 403, sai trạng thái /
// đã đóng → 409. Trả hồ sơ đã đọc (bản chưa khóa) cho bước kiểm body.
func (s *ApplicationWorkflowService) precheck(ctx context.Context, staff *models.StaffAccount, id uint,
	action workflow.Action) (*models.Application, error) {
	app, err := s.store.Applications.FindInScope(ctx, scopeOf(staff), id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.NotFound(msgApplicationNotFound)
	}
	if err != nil {
		return nil, err
	}
	dept, err := holderDepartment(ctx, s.store, app)
	if err != nil {
		return nil, err
	}
	switch err := workflow.Can(workflowActor(staff), workflowState(app, dept), action); {
	case errors.Is(err, workflow.ErrNotAllowed):
		return nil, apperr.Forbidden(msgNotAllowedAction)
	case errors.Is(err, workflow.ErrWrongState):
		return nil, apperr.Conflict(msgWrongStateAction)
	default:
		return app, err
	}
}

// perform chạy một thao tác trong một transaction: khóa dòng hồ sơ FIRST, hỏi lại workflow trên dòng đã khóa (trượt =
// có người vừa đổi hồ sơ → 409), phần riêng của thao tác (fn), một dòng history, thông báo, rồi đọc chi tiết mới ngay
// trong transaction để sau COMMIT không còn bước nào có thể lỗi. Email và activity log chạy sau commit. Transaction
// không hủy theo client nhưng có hạn riêng (quá hạn → 503).
func (s *ApplicationWorkflowService) perform(ctx context.Context, staff *models.StaffAccount, id uint,
	action workflow.Action, fn step) (*dto.AdminApplicationDetailResponse, error) {
	txCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.txTimeout)
	defer cancel()
	var (
		res     *stepResult
		detail  dto.AdminApplicationDetailResponse
		notice  models.Notification
		citizen *models.Citizen
	)
	err := s.store.Transaction(txCtx, func(tx *repository.ApplicationStore) error {
		app, err := tx.Applications.LockForUpdate(txCtx, id)
		if errors.Is(err, repository.ErrNotFound) {
			return apperr.NotFound(msgApplicationNotFound)
		}
		if err != nil {
			return err
		}
		dept, err := holderDepartment(txCtx, tx, app)
		if err != nil {
			return err
		}
		if workflow.Can(workflowActor(staff), workflowState(app, dept), action) != nil {
			return apperr.Conflict(msgChangedMeanwhile)
		}
		if res, err = fn(txCtx, tx, app); err != nil {
			return err
		}
		h := res.history
		h.ApplicationID, h.StaffAccountID, h.Action = id, &staff.ID, models.HistoryAction(action)
		if err := tx.Submissions.AddHistory(txCtx, &h); err != nil {
			return err
		}
		d, err := tx.Applications.FindAdminDetail(txCtx, scopeOf(staff), id)
		if err != nil {
			return err
		}
		if detail, err = newAdminApplicationDetail(d, staff); err != nil {
			return err
		}
		if res.notice == nil {
			res.markReachedCommit()
			return nil
		}
		if citizen, err = tx.Citizens.FindByID(txCtx, app.CitizenID); err != nil {
			return err
		}
		note := ""
		if h.Note != nil {
			note = *h.Note
		}
		title, body := res.notice.build(d.ServiceName, d.Code, note)
		notice = models.Notification{CitizenID: app.CitizenID, ApplicationID: &id, Type: res.notice.typ, Title: title, Body: body}
		if err := tx.Submissions.CreateNotification(txCtx, &notice); err != nil {
			return err
		}
		res.markReachedCommit()
		return nil
	})
	if errors.Is(err, context.DeadlineExceeded) {
		slog.WarnContext(ctx, "transaction xử lý hồ sơ quá hạn", slog.Uint64("application_id", uint64(id)),
			slog.String("action", string(action)), slog.Any("error", err))
		return nil, apperr.Unavailable(msgWorkflowBusy)
	}
	if err != nil {
		return nil, err
	}
	if res.notice != nil {
		s.emails.SendAfterCommit(citizen, notice)
	}
	s.activity.Log(ctx, res.log)
	return &detail, nil
}
