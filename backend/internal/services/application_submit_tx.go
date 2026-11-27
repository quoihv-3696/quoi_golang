package services

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/formschema"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// create chạy transaction nộp hồ sơ. Thứ tự khóa dòng: công dân → phòng ban của dịch vụ → cán bộ được giao → dịch vụ
// (cùng thứ tự phòng ban → cán bộ → dịch vụ với các thao tác quản trị, không tạo vòng chờ). Mọi khóa là FOR SHARE nên các
// lần nộp song song không chờ nhau, chỉ chờ thao tác xóa / khóa / sửa. validated là dịch vụ đã đọc lúc kiểm form: đổi
// phòng hay sửa sau đó thì 409 để công dân tải lại form. INSERT hồ sơ kèm idempotencyKey: unique index mới chỉ làm hai
// transaction CÙNG (công dân, key) chờ nhau ở dòng index, mà hai transaction đó đều chỉ giữ các khóa FOR SHARE tương
// thích nhau ở bốn bước đầu nên không tạo vòng chờ mới (bên chờ chỉ chờ bên kia commit / rollback). *reachedCommit đặt
// true ở cuối callback: sau đó chỉ còn COMMIT, lỗi lúc đó là kết quả không rõ. Trả thêm thông báo đã tạo và công dân vừa khóa (bản mới nhất,
// cho email).
func (s *ApplicationSubmitService) create(ctx context.Context, citizenID uint, validated *models.ServiceType,
	sub formschema.Submission, saved []savedFile, idempotencyKey string, reachedCommit *bool) (*SubmitResult, models.Notification, *models.Citizen, error) {
	var (
		result  *SubmitResult
		notice  models.Notification
		citizen *models.Citizen
	)
	err := s.store.Transaction(ctx, func(tx *repository.ApplicationStore) error {
		var err error
		if citizen, err = tx.Citizens.LockShared(ctx, citizenID); err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return apperr.Unauthorized(msgSessionInvalid)
			}
			return err
		}
		if citizen.Status == models.AccountLocked {
			return apperr.AccountLocked()
		}
		dept, err := tx.Departments.LockShared(ctx, validated.DepartmentID)
		if err != nil {
			// Phòng đã xóa thì mọi dịch vụ của phòng đã bị tắt: coi như dịch vụ không còn nhận hồ sơ.
			return notFoundAs(err, msgServiceNotAccepting)
		}
		// Cán bộ được khóa TRƯỚC dịch vụ: các thao tác quản trị khóa theo phòng ban → cán bộ → dịch vụ (vd. gán cán bộ
		// phụ trách), khóa dịch vụ rồi mới khóa cán bộ sẽ tạo vòng chờ (deadlock). Hệ quả chấp nhận được: cán bộ bị gỡ
		// khỏi dịch vụ giữa lúc chọn và lúc khóa dịch vụ vẫn nhận hồ sơ này (vẫn đang hoạt động, cùng phòng).
		assignee, err := tx.Submissions.PickAssignee(ctx, validated.ID, dept)
		if err != nil {
			return err
		}
		svc, err := tx.Services.LockShared(ctx, validated.ID)
		if err != nil {
			return notFoundAs(err, msgServiceNotAccepting)
		}
		switch {
		case !svc.IsActive:
			return apperr.NotFound(msgServiceNotAccepting)
		case svc.DepartmentID != validated.DepartmentID:
			return apperr.Conflict(msgServiceMoved)
		case !sameInstant(svc.UpdatedAt, validated.UpdatedAt):
			return apperr.Stale(msgServiceUpdated)
		}

		submittedAt := s.now().Truncate(time.Microsecond)
		code, err := tx.Submissions.NextCode(ctx, submittedAt)
		if err != nil {
			return err
		}
		app, err := newApplication(code, citizen.ID, svc, assignee, sub, submittedAt, idempotencyKey)
		if err != nil {
			return err
		}
		if err := tx.Submissions.CreateApplication(ctx, app); err != nil {
			return err
		}
		if err := tx.Submissions.AddDocuments(ctx, newDocuments(app.ID, saved)); err != nil {
			return err
		}
		received := models.StatusReceived
		if err := tx.Submissions.AddHistory(ctx, &models.ApplicationHistory{ApplicationID: app.ID, RecipientID: assignee,
			Action: models.ActionSubmit, ToStatus: &received}); err != nil {
			return err
		}
		title, body := receivedNotice(svc.Name, code, submittedAt)
		notice = models.Notification{CitizenID: citizen.ID, ApplicationID: &app.ID, Type: models.NotificationReceived,
			Title: title, Body: body}
		if err := tx.Submissions.CreateNotification(ctx, &notice); err != nil {
			return err
		}
		if err := addNotificationCreated(ctx, tx.Outbox, notice, svc.Name, code, "",
			s.emails.EmailBlock(citizen, code)); err != nil {
			return err
		}
		statusName, err := tx.Submissions.StatusName(ctx, received)
		if err != nil {
			return err
		}
		result = &SubmitResult{ID: app.ID, Code: code, Status: received, StatusName: statusName, SubmittedAt: submittedAt}
		*reachedCommit = true
		return nil
	})
	return result, notice, citizen, err
}

// newApplication dựng hồ sơ mới: form_data là giá trị đã chuẩn hóa của trường không phải file, form_fields là bản chụp
// các trường đang bật để hồ sơ vẫn đọc được khi admin sửa form sau này.
func newApplication(code string, citizenID uint, svc *models.ServiceType, assignee *uint, sub formschema.Submission,
	submittedAt time.Time, idempotencyKey string) (*models.Application, error) {
	data, err := json.Marshal(sub.Values)
	if err != nil {
		return nil, err
	}
	snapshot, err := json.Marshal(sub.Fields)
	if err != nil {
		return nil, err
	}
	var key *string
	if idempotencyKey != "" {
		key = &idempotencyKey
	}
	return &models.Application{IdempotencyKey: key, Code: code, CitizenID: citizenID, ServiceTypeID: svc.ID, DepartmentID: svc.DepartmentID,
		AssigneeID: assignee, Status: models.StatusReceived, FormData: data, FormFields: snapshot, SubmittedAt: submittedAt}, nil
}

func newDocuments(applicationID uint, saved []savedFile) []models.ApplicationDocument {
	docs := make([]models.ApplicationDocument, len(saved))
	for i, f := range saved {
		key := f.fieldKey
		docs[i] = models.ApplicationDocument{ApplicationID: applicationID, Kind: models.DocumentSubmission, FieldKey: &key,
			FileName: f.stored.FileName, StoragePath: f.stored.Path, MimeType: f.stored.MimeType, SizeBytes: f.stored.Size}
	}
	return docs
}
