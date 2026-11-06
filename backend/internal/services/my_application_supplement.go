package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
	"github.com/awesome-academy/quoi_golang/backend/internal/workflow"
)

// maxSupplementNoteLen là số ký tự tối đa của ghi chú nộp bổ sung.
const maxSupplementNoteLen = 2000

// CheckSupplement kiểm công dân được nộp bổ sung hồ sơ code chưa (404 không phải chủ / không có, 409 sai trạng thái,
// 503 chưa có nơi lưu tệp) mà chưa đọc body: handler gọi trước khi đọc multipart để mã của người khác không bắt server
// đệm cả body. Supplement kiểm lại trong transaction nên kết quả này chỉ là cổng sớm.
func (s *MyApplicationService) CheckSupplement(ctx context.Context, citizenID uint, code string) error {
	_, err := s.supplementTarget(ctx, citizenID, code)
	return err
}

func (s *MyApplicationService) supplementTarget(ctx context.Context, citizenID uint, code string) (*models.Application, error) {
	if !applicationCodePattern.MatchString(code) {
		return nil, apperr.NotFound(msgApplicationNotFound)
	}
	app, err := s.store.Applications.FindOwnByCode(ctx, citizenID, code)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.NotFound(msgApplicationNotFound)
	}
	if err != nil {
		return nil, err
	}
	if err := supplementAllowed(app, citizenID); err != nil {
		return nil, err
	}
	if s.storage == nil {
		return nil, apperr.Unavailable(msgNoStorage)
	}
	return app, nil
}

// Supplement để công dân nộp bổ sung hồ sơ code đang "yêu cầu bổ sung": thêm tài liệu kind supplement, hồ sơ sang
// "đang xử lý" (người giữ không đổi), ghi lịch sử. Thứ tự: CheckSupplement (404 / 409 / 503) → note và tệp (422) → lưu
// tệp (sai loại 422 ở ô tệp, quá lớn 413) → transaction (quá hạn 503). Chi tiết hồ sơ mới đọc ngay trong transaction nên
// sau COMMIT không còn bước nào có thể lỗi: hoặc commit hết và trả chi tiết, hoặc không gì được ghi. Lỗi ở bước nào thì
// xóa mọi tệp đã lưu, không để rác.
func (s *MyApplicationService) Supplement(ctx context.Context, citizen *models.Citizen, code, note string, parts []SubmitPart) (*dto.MyApplicationDetailResponse, error) {
	app, err := s.supplementTarget(ctx, citizen.ID, code)
	if err != nil {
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
	committed := false
	defer func() {
		if !committed {
			deleteStored(s.storage, saved)
		}
	}()
	// Như nộp hồ sơ: transaction không hủy theo client nhưng có hạn riêng.
	txCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.txTimeout)
	defer cancel()
	var detail dto.MyApplicationDetailResponse
	err = s.store.Transaction(txCtx, func(tx *repository.ApplicationStore) error {
		if err := addSupplement(txCtx, tx, citizen.ID, app.ID, note, saved); err != nil {
			return err
		}
		d, err := tx.Applications.FindOwnDetail(txCtx, citizen.ID, app.Code)
		if err != nil {
			return err
		}
		detail, err = newMyApplicationDetail(d, citizen.ID)
		return err
	})
	if errors.Is(err, context.DeadlineExceeded) {
		slog.WarnContext(ctx, "transaction nộp bổ sung quá hạn", slog.Uint64("application_id", uint64(app.ID)), slog.Any("error", err))
		return nil, apperr.Unavailable(msgSupplementBusy)
	}
	if err != nil {
		return nil, err
	}
	committed = true

	// Không ghi nội dung ghi chú (có thể chứa thông tin cá nhân), chỉ mã hồ sơ.
	s.activity.Log(ctx, ActivityEntry{Action: models.ActionApplicationSupplement, EntityType: models.EntityApplication,
		EntityID: app.ID, Description: fmt.Sprintf("Nộp bổ sung hồ sơ %s", app.Code)})
	return &detail, nil
}

// addSupplement là phần trong transaction: khóa hồ sơ, kiểm lại người nộp và trạng thái trên dòng đã khóa (hai lần nộp
// bổ sung song song chỉ một lần thắng), thêm tài liệu, đổi trạng thái có điều kiện và ghi lịch sử.
func addSupplement(ctx context.Context, tx *repository.ApplicationStore, citizenID, id uint, note string, saved []savedFile) error {
	app, err := tx.Applications.LockForUpdate(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return apperr.NotFound(msgApplicationNotFound)
	}
	if err != nil {
		return err
	}
	if err := supplementAllowed(app, citizenID); err != nil {
		return err
	}
	docs := make([]models.ApplicationDocument, len(saved))
	for i, f := range saved {
		docs[i] = models.ApplicationDocument{ApplicationID: id, Kind: models.DocumentSupplement, FileName: f.stored.FileName,
			StoragePath: f.stored.Path, MimeType: f.stored.MimeType, SizeBytes: f.stored.Size}
	}
	if err := tx.Submissions.AddDocuments(ctx, docs); err != nil {
		return err
	}
	// Một câu UPDATE cho trạng thái và "chưa xem" (hồ sơ quay lại người đang giữ như việc mới, badge của cán bộ): sửa
	// dòng hồ sơ lần thứ hai trong cùng transaction làm Postgres kiểm lại mọi khóa ngoại của dòng (FOR KEY SHARE phòng
	// ban, dịch vụ, công dân, người giữ) → chờ / deadlock với thao tác admin khóa các dòng đó FOR UPDATE (D52).
	ok, err := tx.Applications.UpdateStatusFields(ctx, id, models.StatusSupplementRequired, models.StatusProcessing,
		map[string]any{"assignee_seen_at": nil})
	if err != nil {
		return err
	}
	if !ok {
		return apperr.Conflict(msgNotSupplementState)
	}
	from, to := models.StatusSupplementRequired, models.StatusProcessing
	h := &models.ApplicationHistory{ApplicationID: id, Action: models.ActionSupplement, FromStatus: &from, ToStatus: &to}
	if note != "" {
		h.Note = &note
	}
	return tx.Submissions.AddHistory(ctx, h)
}

// supplementAllowed hỏi workflow công dân citizenID (người gọi API, không lấy từ hồ sơ) có được nộp bổ sung app không:
// không phải chủ hồ sơ → 404, sai trạng thái / hồ sơ đã đóng → 409.
func supplementAllowed(app *models.Application, citizenID uint) error {
	state := workflow.State{Status: app.Status, AssigneeID: app.AssigneeID, DepartmentID: app.DepartmentID,
		CitizenID: app.CitizenID, Returned: app.ReturnedAt != nil}
	err := workflow.Can(workflow.CitizenActor(citizenID), state, workflow.Supplement)
	switch {
	case errors.Is(err, workflow.ErrNotAllowed):
		return apperr.NotFound(msgApplicationNotFound)
	case errors.Is(err, workflow.ErrWrongState):
		return apperr.Conflict(msgNotSupplementState)
	}
	return err
}

func checkSupplement(note string, parts []SubmitPart) error {
	fields := map[string]string{}
	switch {
	case !validText(note):
		fields["note"] = "Ghi chú chứa ký tự không hợp lệ"
	case utf8.RuneCountInString(note) > maxSupplementNoteLen:
		fields["note"] = fmt.Sprintf("Ghi chú tối đa %d ký tự", maxSupplementNoteLen)
	}
	if len(parts) == 0 {
		fields["files"] = "Cần đính kèm ít nhất một tệp"
	}
	if len(fields) > 0 {
		return apperr.Validation(fields)
	}
	return nil
}

// saveSupplementFiles lưu các tệp theo thứ tự ô. Lỗi ở tệp nào thì xóa các tệp đã lưu rồi trả lỗi: sai loại → 422 ở ô
// tệp đó (file_N), quá lớn → 413.
func saveSupplementFiles(ctx context.Context, files storage.Storage, parts []SubmitPart) ([]savedFile, error) {
	var saved []savedFile
	for _, p := range parts {
		stored, err := files.Save(ctx, p.FileName, p.Content)
		if err != nil {
			deleteStored(files, saved)
			switch {
			case errors.Is(err, storage.ErrUnsupportedType):
				return nil, apperr.Invalid(p.Name, "Tệp chỉ nhận định dạng pdf, jpg hoặc png")
			case errors.Is(err, storage.ErrTooLarge):
				return nil, apperr.TooLarge(fmt.Sprintf("Tệp ở ô %s vượt dung lượng cho phép", p.Name))
			}
			return nil, fmt.Errorf("lưu tệp ở ô %s: %w", p.Name, err)
		}
		saved = append(saved, savedFile{stored: stored})
	}
	return saved, nil
}
