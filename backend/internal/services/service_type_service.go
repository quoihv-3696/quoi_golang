package services

import (
	"context"
	"fmt"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// ServiceTypeQuery là bộ lọc danh sách dịch vụ; 0 / nil = không lọc theo trường đó.
type ServiceTypeQuery struct {
	Q            string
	CategoryID   uint
	DepartmentID uint
	IsActive     *bool
}

// ServiceTypeService quản lý dịch vụ: super admin ghi; manager chỉ xem dịch vụ phòng mình (kiểm ở đây, không chỉ ở
// UI / route).
type ServiceTypeService struct {
	store    *repository.ServiceTypeStore
	activity ActivityRecorder
	// catalog đánh dấu cache danh mục công khai đã cũ sau mỗi thay đổi đã commit; nil = không có cache.
	catalog CatalogInvalidator
}

func NewServiceTypeService(store *repository.ServiceTypeStore, activity ActivityRecorder, catalog CatalogInvalidator) *ServiceTypeService {
	return &ServiceTypeService{store: store, activity: activity, catalog: catalog}
}

// List trả dịch vụ theo bộ lọc; manager luôn bị giới hạn trong phòng mình (lọc phòng khác hoặc chưa thuộc phòng → rỗng).
func (s *ServiceTypeService) List(ctx context.Context, viewer *models.StaffAccount, q ServiceTypeQuery,
	p pagination.Page) ([]repository.ServiceTypeRow, int64, error) {
	if err := validateKeyword(q.Q); err != nil {
		return nil, 0, err
	}
	f := repository.ServiceTypeFilter{Q: q.Q, CategoryID: q.CategoryID, DepartmentID: q.DepartmentID, IsActive: q.IsActive}
	if viewer.Role != models.RoleSuperAdmin {
		if viewer.DepartmentID == nil || (q.DepartmentID != 0 && q.DepartmentID != *viewer.DepartmentID) {
			return nil, 0, nil
		}
		f.DepartmentID = *viewer.DepartmentID
	}
	return s.store.Services.List(ctx, f, p)
}

func (s *ServiceTypeService) Get(ctx context.Context, viewer *models.StaffAccount, id uint) (*repository.ServiceTypeRow, error) {
	return findVisibleService(ctx, s.store, viewer, id)
}

func (s *ServiceTypeService) Create(ctx context.Context, req dto.ServiceTypeRequest) (*repository.ServiceTypeRow, error) {
	normalizeServiceType(&req)
	if err := validateServiceType(req); err != nil {
		return nil, err
	}
	svc := &models.ServiceType{}
	applyServiceType(svc, req)
	err := s.store.Transaction(ctx, func(tx *repository.ServiceTypeStore) error {
		if err := lockServiceReferences(ctx, tx, req.CategoryID, req.DepartmentID); err != nil {
			return err
		}
		if err := rejectTakenServiceCode(ctx, tx, req.Code, 0); err != nil {
			return err
		}
		return serviceConflict(tx.Services.Create(ctx, svc))
	})
	if err != nil {
		return nil, err
	}
	invalidateCatalog(ctx, s.catalog)
	s.activity.Log(ctx, ActivityEntry{Action: models.ActionServiceTypeCreate, EntityType: models.EntityServiceType,
		EntityID: svc.ID, Description: fmt.Sprintf("Tạo dịch vụ %s (%s)", svc.Name, svc.Code)})
	return s.store.Services.Find(ctx, svc.ID)
}

// Update sửa dịch vụ (PUT thay toàn bộ). Khóa lạc quan theo updated_at. Đổi phòng ban thì bỏ mọi cán bộ phụ trách cũ
// (họ thuộc phòng cũ); hồ sơ đã nộp giữ phòng ban lúc nộp nên phòng cũ xử lý tiếp. Dịch vụ của phòng đã xóa phải
// chuyển sang phòng còn hoạt động mới sửa được (department_id → 422), để không bật lại dịch vụ của phòng đã xóa.
func (s *ServiceTypeService) Update(ctx context.Context, id uint, full dto.UpdateServiceTypeRequest) (*repository.ServiceTypeRow, error) {
	req := full.ServiceTypeRequest
	normalizeServiceType(&req)
	if err := validateServiceType(req); err != nil {
		return nil, err
	}
	if full.UpdatedAt == nil {
		return nil, apperr.Invalid("updated_at", "Thiếu thời điểm đã đọc dịch vụ, vui lòng tải lại trang")
	}
	current, err := findVisibleService(ctx, s.store, nil, id)
	if err != nil {
		return nil, err
	}
	var svc *models.ServiceType
	var removed []models.StaffAccount
	err = s.store.Transaction(ctx, func(tx *repository.ServiceTypeStore) error {
		if err := lockCurrentDepartment(ctx, tx, current.DepartmentID); err != nil {
			return err
		}
		if err := lockServiceReferences(ctx, tx, req.CategoryID, req.DepartmentID); err != nil {
			return err
		}
		var err error
		if svc, err = lockService(ctx, tx, id); err != nil {
			return err
		}
		if !sameInstant(svc.UpdatedAt, *full.UpdatedAt) {
			return apperr.Stale(msgServiceChanged)
		}
		if err := rejectTakenServiceCode(ctx, tx, req.Code, id); err != nil {
			return err
		}
		if svc.DepartmentID != req.DepartmentID {
			if removed, err = tx.Assignments.RemoveAll(ctx, id); err != nil {
				return err
			}
		}
		applyServiceType(svc, req)
		return serviceConflict(tx.Services.Update(ctx, svc))
	})
	if err != nil {
		return nil, err
	}
	moved := ""
	if len(removed) > 0 {
		moved = fmt.Sprintf(", chuyển phòng ban: bỏ %d cán bộ phụ trách", len(removed))
	}
	invalidateCatalog(ctx, s.catalog)
	s.activity.Log(ctx, ActivityEntry{Action: models.ActionServiceTypeUpdate, EntityType: models.EntityServiceType,
		EntityID: id, Description: fmt.Sprintf("Sửa dịch vụ %s (%s)%s", svc.Name, svc.Code, moved)})
	s.logUnassigned(ctx, svc, removed, "dịch vụ chuyển phòng ban")
	return s.store.Services.Find(ctx, id)
}

// Delete xóa mềm dịch vụ. Còn hồ sơ chưa đóng (chưa trả kết quả) → 409. Xóa được thì cùng transaction bỏ mọi cán bộ
// phụ trách (FK RESTRICT không tự dọn khi xóa mềm).
func (s *ServiceTypeService) Delete(ctx context.Context, id uint) error {
	current, err := findVisibleService(ctx, s.store, nil, id)
	if err != nil {
		return err
	}
	var svc *models.ServiceType
	var removed []models.StaffAccount
	err = s.store.Transaction(ctx, func(tx *repository.ServiceTypeStore) error {
		if err := lockCurrentDepartment(ctx, tx, current.DepartmentID); err != nil {
			return err
		}
		var err error
		if svc, err = lockService(ctx, tx, id); err != nil {
			return err
		}
		if svc.DepartmentID != current.DepartmentID {
			return apperr.Conflict(msgServiceMoved)
		}
		open, err := tx.Applications.CountUnreturnedByService(ctx, id)
		if err != nil {
			return err
		}
		if open > 0 {
			return apperr.Conflict(fmt.Sprintf("Dịch vụ còn %d hồ sơ chưa trả kết quả: tắt dịch vụ để không nhận hồ sơ mới, xử lý xong rồi mới xóa", open))
		}
		if removed, err = tx.Assignments.RemoveAll(ctx, id); err != nil {
			return err
		}
		return tx.Services.SoftDelete(ctx, id)
	})
	if err != nil {
		return err
	}
	invalidateCatalog(ctx, s.catalog)
	s.activity.Log(ctx, ActivityEntry{Action: models.ActionServiceTypeDelete, EntityType: models.EntityServiceType, EntityID: id,
		Description: fmt.Sprintf("Xóa dịch vụ %s (%s): bỏ %d cán bộ phụ trách", svc.Name, svc.Code, len(removed))})
	s.logUnassigned(ctx, svc, removed, "xóa dịch vụ")
	return nil
}

// logUnassigned ghi một dòng service.unassign cho mỗi cán bộ bị bỏ phụ trách: tra được lịch sử phụ trách từng dịch vụ.
func (s *ServiceTypeService) logUnassigned(ctx context.Context, svc *models.ServiceType, removed []models.StaffAccount, reason string) {
	for _, staff := range removed {
		s.activity.Log(ctx, ActivityEntry{Action: models.ActionServiceUnassign, EntityType: models.EntityServiceType, EntityID: svc.ID,
			Description: fmt.Sprintf("Bỏ %s phụ trách dịch vụ %s (%s) do %s", staff.FullName, svc.Name, svc.Code, reason)})
	}
}

// applyServiceType chép dữ liệu đã kiểm vào bản ghi (form_fields lưu bản đã chuẩn hóa).
func applyServiceType(svc *models.ServiceType, req dto.ServiceTypeRequest) {
	svc.Code, svc.Name, svc.Description, svc.Requirements = req.Code, req.Name, req.Description, req.Requirements
	svc.CategoryID, svc.DepartmentID = req.CategoryID, req.DepartmentID
	svc.ProcessingTimeDays, svc.Fee, svc.IsActive = req.ProcessingTimeDays, req.Fee, req.IsActive
	svc.FormFields = models.MustJSON(req.FormFields)
}
