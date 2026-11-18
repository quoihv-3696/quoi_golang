package services

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

const (
	msgCategoryNotFound = "Không tìm thấy nhóm dịch vụ"
	msgCategoryCodeUsed = "Mã nhóm dịch vụ đã được dùng"
	msgCategoryChanged  = "Nhóm dịch vụ vừa được sửa ở nơi khác, vui lòng tải lại trang rồi sửa lại"

	maxCategoryNameLen        = 255
	maxCategoryDescriptionLen = 1000
	maxCategorySortOrder      = 9999
)

// ServiceCategoryService quản lý nhóm dịch vụ: manager / super admin xem (bộ lọc), chỉ super admin ghi (route).
type ServiceCategoryService struct {
	store    *repository.ServiceTypeStore
	activity ActivityRecorder
	// catalog đánh dấu cache danh mục công khai đã cũ sau mỗi thay đổi đã commit; nil = không có cache.
	catalog CatalogInvalidator
}

func NewServiceCategoryService(store *repository.ServiceTypeStore, activity ActivityRecorder, catalog CatalogInvalidator) *ServiceCategoryService {
	return &ServiceCategoryService{store: store, activity: activity, catalog: catalog}
}

func (s *ServiceCategoryService) List(ctx context.Context) ([]repository.CategoryRow, error) {
	return s.store.Categories.List(ctx)
}

func (s *ServiceCategoryService) Create(ctx context.Context, req dto.ServiceCategoryRequest) (*repository.CategoryRow, error) {
	normalizeCategory(&req)
	if err := validateCategory(req); err != nil {
		return nil, err
	}
	category := &models.ServiceCategory{Code: req.Code, Name: req.Name, Description: req.Description, SortOrder: req.SortOrder}
	err := s.store.Transaction(ctx, func(tx *repository.ServiceTypeStore) error {
		if err := rejectTakenCategoryCode(ctx, tx, req.Code, 0); err != nil {
			return err
		}
		return categoryConflict(tx.Categories.Create(ctx, category))
	})
	if err != nil {
		return nil, err
	}
	invalidateCatalog(ctx, s.catalog)
	s.activity.Log(ctx, ActivityEntry{Action: models.ActionServiceCategoryCreate, EntityType: models.EntityServiceCategory,
		EntityID: category.ID, Description: fmt.Sprintf("Tạo nhóm dịch vụ %s (%s)", category.Name, category.Code)})
	return s.store.Categories.Find(ctx, category.ID)
}

// Update sửa nhóm (PUT thay toàn bộ). Khóa lạc quan: updated_at gửi lên phải khớp bản đang lưu, lệch → 409.
func (s *ServiceCategoryService) Update(ctx context.Context, id uint, full dto.UpdateServiceCategoryRequest) (*repository.CategoryRow, error) {
	req := full.ServiceCategoryRequest
	normalizeCategory(&req)
	if err := validateCategory(req); err != nil {
		return nil, err
	}
	if full.UpdatedAt == nil {
		return nil, apperr.Invalid("updated_at", "Thiếu thời điểm đã đọc nhóm dịch vụ, vui lòng tải lại trang")
	}
	var category *models.ServiceCategory
	err := s.store.Transaction(ctx, func(tx *repository.ServiceTypeStore) error {
		var err error
		if category, err = lockCategory(ctx, tx, id); err != nil {
			return err
		}
		if !sameInstant(category.UpdatedAt, *full.UpdatedAt) {
			return apperr.Stale(msgCategoryChanged)
		}
		if err := rejectTakenCategoryCode(ctx, tx, req.Code, id); err != nil {
			return err
		}
		category.Code, category.Name, category.Description, category.SortOrder = req.Code, req.Name, req.Description, req.SortOrder
		return categoryConflict(tx.Categories.Update(ctx, category))
	})
	if err != nil {
		return nil, err
	}
	invalidateCatalog(ctx, s.catalog)
	s.activity.Log(ctx, ActivityEntry{Action: models.ActionServiceCategoryUpdate, EntityType: models.EntityServiceCategory,
		EntityID: id, Description: fmt.Sprintf("Sửa nhóm dịch vụ %s (%s)", category.Name, category.Code)})
	return s.store.Categories.Find(ctx, id)
}

// Delete xóa mềm nhóm. Còn dịch vụ chưa xóa (kể cả đang tắt) → 409. Nhóm bị khóa FOR UPDATE nên không có dịch vụ
// nào được thêm / chuyển vào nhóm giữa lúc đếm và lúc xóa (thêm dịch vụ giữ khóa chia sẻ trên nhóm).
func (s *ServiceCategoryService) Delete(ctx context.Context, id uint) error {
	var category *models.ServiceCategory
	err := s.store.Transaction(ctx, func(tx *repository.ServiceTypeStore) error {
		var err error
		if category, err = lockCategory(ctx, tx, id); err != nil {
			return err
		}
		n, err := tx.Categories.CountServices(ctx, id)
		if err != nil {
			return err
		}
		if n > 0 {
			return apperr.Conflict(fmt.Sprintf("Nhóm còn %d dịch vụ: chuyển dịch vụ sang nhóm khác hoặc xóa dịch vụ trước", n))
		}
		return tx.Categories.SoftDelete(ctx, id)
	})
	if err != nil {
		return err
	}
	invalidateCatalog(ctx, s.catalog)
	s.activity.Log(ctx, ActivityEntry{Action: models.ActionServiceCategoryDelete, EntityType: models.EntityServiceCategory,
		EntityID: id, Description: fmt.Sprintf("Xóa nhóm dịch vụ %s (%s)", category.Name, category.Code)})
	return nil
}

func normalizeCategory(req *dto.ServiceCategoryRequest) {
	req.Code = strings.TrimSpace(req.Code)
	req.Name = strings.TrimSpace(req.Name)
	req.Description = trimOptional(req.Description)
}

// validateCategory kiểm từng trường, báo mọi lỗi cùng lúc (422).
func validateCategory(req dto.ServiceCategoryRequest) error {
	fields := map[string]string{}
	if reason := checkCode(req.Code, "Mã nhóm"); reason != "" {
		fields["code"] = reason
	}
	if reason := checkRequiredText(req.Name, "Tên nhóm", maxCategoryNameLen); reason != "" {
		fields["name"] = reason
	}
	if reason := checkOptionalText(req.Description, "Mô tả", maxCategoryDescriptionLen); reason != "" {
		fields["description"] = reason
	}
	if req.SortOrder < 0 || req.SortOrder > maxCategorySortOrder {
		fields["sort_order"] = fmt.Sprintf("Thứ tự hiển thị phải từ 0 đến %d", maxCategorySortOrder)
	}
	if len(fields) > 0 {
		return apperr.Validation(fields)
	}
	return nil
}

func lockCategory(ctx context.Context, tx *repository.ServiceTypeStore, id uint) (*models.ServiceCategory, error) {
	category, err := tx.Categories.Lock(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.NotFound(msgCategoryNotFound)
	}
	return category, err
}

func rejectTakenCategoryCode(ctx context.Context, tx *repository.ServiceTypeStore, code string, exceptID uint) error {
	taken, err := tx.Categories.CodeTaken(ctx, code, exceptID)
	if err != nil {
		return err
	}
	if taken {
		return apperr.ConflictFields(msgCategoryCodeUsed, map[string]string{"code": msgCategoryCodeUsed})
	}
	return nil
}

// categoryConflict: unique index chặn một request khác vừa ghi trùng mã sau lúc kiểm.
func categoryConflict(err error) error {
	if errors.Is(err, repository.ErrDuplicate) {
		return apperr.ConflictFields(msgCategoryCodeUsed, map[string]string{"code": msgCategoryCodeUsed})
	}
	return err
}
