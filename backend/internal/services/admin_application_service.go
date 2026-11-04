package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
)

const (
	msgNotReturned  = "Chỉ xóa được hồ sơ đã trả kết quả"
	msgDateLayout   = "Ngày phải có dạng YYYY-MM-DD"
	msgOnlySuperDel = "Chỉ super admin được xóa hồ sơ"
)

// AdminApplicationQuery là tham số lọc danh sách hồ sơ chưa kiểm (chuỗi thô từ query string).
type AdminApplicationQuery struct {
	Tab, Status, CitizenQ, From, To string
	ServiceTypeID, AssigneeID       uint
}

// AdminApplicationService để cán bộ xem hồ sơ theo phạm vi của mình và super admin xóa mềm hồ sơ đã trả kết quả. Mọi
// truy vấn đi qua repository.ApplicationScope: hồ sơ ngoài phạm vi và hồ sơ không có đều là 404.
type AdminApplicationService struct {
	store *repository.ApplicationStore
	// storage nil khi chưa cấu hình nơi lưu tệp: xem danh sách / chi tiết vẫn chạy, tải tệp trả 503.
	storage  storage.Storage
	activity ActivityRecorder
}

func NewAdminApplicationService(store *repository.ApplicationStore, files storage.Storage, activity ActivityRecorder) *AdminApplicationService {
	return &AdminApplicationService{store: store, storage: files, activity: activity}
}

func scopeOf(staff *models.StaffAccount) repository.ScopeActor {
	return repository.ScopeActor{ID: staff.ID, Role: staff.Role, DepartmentID: staff.DepartmentID}
}

// List trả một trang hồ sơ trong phạm vi của cán bộ theo tab và bộ lọc. Tab rỗng: super admin all, còn lại holding.
func (s *AdminApplicationService) List(ctx context.Context, staff *models.StaffAccount, q AdminApplicationQuery,
	p pagination.Page) ([]dto.AdminApplicationListItem, int64, error) {
	f, err := buildAdminFilter(staff, q)
	if err != nil {
		return nil, 0, err
	}
	rows, total, err := s.store.Applications.AdminList(ctx, scopeOf(staff), f, p)
	if err != nil {
		return nil, 0, err
	}
	items := make([]dto.AdminApplicationListItem, len(rows))
	for i, r := range rows {
		items[i] = newAdminListItem(r, f.Tab)
	}
	return items, total, nil
}

func buildAdminFilter(staff *models.StaffAccount, q AdminApplicationQuery) (repository.AdminApplicationFilter, error) {
	f := repository.AdminApplicationFilter{Tab: q.Tab, Status: models.StatusCode(q.Status), ServiceTypeID: q.ServiceTypeID,
		AssigneeID: q.AssigneeID, CitizenQ: q.CitizenQ}
	if f.Tab == "" {
		f.Tab = repository.TabHolding
		if staff.Role == models.RoleSuperAdmin {
			f.Tab = repository.TabAll
		}
	}
	switch f.Tab {
	case repository.TabHolding, repository.TabHandled:
	case repository.TabAll:
		if staff.Role == models.RoleStaff {
			return f, apperr.Invalid("tab", "Cán bộ chỉ xem được tab holding hoặc handled")
		}
	default:
		return f, apperr.Invalid("tab", "Tab phải là holding, handled hoặc all")
	}
	if q.Status != "" && !validStatus(f.Status) {
		return f, apperr.Invalid("status", "Trạng thái phải là received, processing, supplement_required, approved hoặc rejected")
	}
	if err := validateCitizenQuery(q.CitizenQ); err != nil {
		return f, err
	}
	return f, parseSubmittedRange(&f, q.From, q.To)
}

func validateCitizenQuery(q string) error {
	if err := validateKeyword(q); err != nil {
		return apperr.Invalid("citizen_q", "Từ khóa không hợp lệ hoặc quá dài")
	}
	return nil
}

// parseSubmittedRange đọc from / to (YYYY-MM-DD theo giờ Việt Nam): from tính từ 00:00, to tính hết ngày (cận trên
// không gồm là 00:00 ngày kế tiếp).
func parseSubmittedRange(f *repository.AdminApplicationFilter, from, to string) error {
	var fromAt, toDay time.Time
	if from != "" {
		d, ok := parseVietnamDate(from)
		if !ok {
			return apperr.Invalid("from", msgDateLayout)
		}
		fromAt, f.FromAt = d, &d
	}
	if to != "" {
		d, ok := parseVietnamDate(to)
		if !ok {
			return apperr.Invalid("to", msgDateLayout)
		}
		toDay = d
		before := d.AddDate(0, 0, 1)
		f.ToBefore = &before
	}
	if from != "" && to != "" && fromAt.After(toDay) {
		return apperr.Invalid("from", "Ngày bắt đầu phải trước hoặc bằng ngày kết thúc")
	}
	return nil
}

// UnseenCount là số hồ sơ cán bộ đang giữ mà chưa xem, chưa trả kết quả.
func (s *AdminApplicationService) UnseenCount(ctx context.Context, staff *models.StaffAccount) (int64, error) {
	return s.store.Applications.CountUnseen(ctx, staff.ID)
}

// Get trả chi tiết hồ sơ trong phạm vi của cán bộ.
func (s *AdminApplicationService) Get(ctx context.Context, staff *models.StaffAccount, id uint) (*dto.AdminApplicationDetailResponse, error) {
	d, err := s.store.Applications.FindAdminDetail(ctx, scopeOf(staff), id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.NotFound(msgApplicationNotFound)
	}
	if err != nil {
		return nil, err
	}
	detail, err := newAdminApplicationDetail(d, staff)
	if err != nil {
		return nil, err
	}
	return &detail, nil
}

// Document mở tệp của tài liệu docID thuộc hồ sơ id trong phạm vi của cán bộ; ngoài phạm vi / sai hồ sơ → 404, chưa
// cấu hình nơi lưu tệp → 503 (sau khi đã kiểm phạm vi).
func (s *AdminApplicationService) Document(ctx context.Context, staff *models.StaffAccount, id, docID uint) (*DocumentFile, error) {
	doc, err := s.store.Applications.FindDocumentInScope(ctx, scopeOf(staff), id, docID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.NotFound(msgDocumentNotFound)
	}
	if err != nil {
		return nil, err
	}
	return openStoredDocument(ctx, s.storage, doc)
}

// MarkSeen đánh dấu người đang giữ đã mở hồ sơ. Ngoài phạm vi → 404; trong phạm vi nhưng không phải người giữ hoặc đã
// xem rồi thì không đổi gì (không lỗi). Không ghi activity log: đây là trạng thái hiển thị.
func (s *AdminApplicationService) MarkSeen(ctx context.Context, staff *models.StaffAccount, id uint) error {
	if _, err := s.store.Applications.FindInScope(ctx, scopeOf(staff), id); errors.Is(err, repository.ErrNotFound) {
		return apperr.NotFound(msgApplicationNotFound)
	} else if err != nil {
		return err
	}
	return s.store.Applications.MarkSeen(ctx, staff.ID, id)
}

// Delete xóa mềm hồ sơ đã trả kết quả (chỉ super admin). Khóa dòng hồ sơ FOR UPDATE rồi mới kiểm returned_at, để không
// xóa hồ sơ vừa được thao tác. Tài liệu, lịch sử, thông báo được giữ.
func (s *AdminApplicationService) Delete(ctx context.Context, staff *models.StaffAccount, id uint) error {
	if staff.Role != models.RoleSuperAdmin {
		return apperr.Forbidden(msgOnlySuperDel)
	}
	var code string
	err := s.store.Transaction(ctx, func(tx *repository.ApplicationStore) error {
		app, err := tx.Applications.LockForUpdate(ctx, id)
		if errors.Is(err, repository.ErrNotFound) {
			return apperr.NotFound(msgApplicationNotFound)
		}
		if err != nil {
			return err
		}
		if app.ReturnedAt == nil {
			return apperr.Conflict(msgNotReturned)
		}
		code = app.Code
		return tx.Applications.SoftDelete(ctx, id)
	})
	if err != nil {
		return err
	}
	s.activity.Log(ctx, ActivityEntry{Action: models.ActionApplicationDelete, EntityType: models.EntityApplication,
		EntityID: id, Description: fmt.Sprintf("Xóa hồ sơ %s", code)})
	return nil
}
