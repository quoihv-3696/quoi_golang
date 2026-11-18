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

const (
	msgDepartmentNotFound = "Không tìm thấy phòng ban"
	msgDepartmentCodeUsed = "Mã phòng ban đã được dùng"
	msgDepartmentChanged  = "Phòng ban vừa được sửa ở nơi khác, vui lòng tải lại trang rồi sửa lại"
)

// DepartmentService quản lý phòng ban và trưởng phòng. Super admin ghi; manager chỉ xem phòng mình (kiểm ở đây, không
// chỉ ở UI / route).
type DepartmentService struct {
	store    *repository.DepartmentStore
	activity ActivityRecorder
	// catalog đánh dấu cache danh mục công khai đã cũ sau mỗi thay đổi đã commit; nil = không có cache.
	catalog CatalogInvalidator
}

func NewDepartmentService(store *repository.DepartmentStore, activity ActivityRecorder, catalog CatalogInvalidator) *DepartmentService {
	return &DepartmentService{store: store, activity: activity, catalog: catalog}
}

func (s *DepartmentService) List(ctx context.Context, viewer *models.StaffAccount, q string, p pagination.Page) ([]repository.DepartmentRow, int64, error) {
	if !validText(q) || len([]rune(q)) > maxDepartmentNameLen {
		return nil, 0, apperr.Invalid("q", "Từ khóa không hợp lệ (tối đa 255 ký tự)")
	}
	f := repository.DepartmentFilter{Q: q}
	if viewer.Role != models.RoleSuperAdmin {
		if viewer.DepartmentID == nil {
			return nil, 0, nil
		}
		f.OnlyID = *viewer.DepartmentID
	}
	return s.store.Departments.List(ctx, f, p)
}

// Get trả phòng ban viewer được xem (xem findVisibleDepartment).
func (s *DepartmentService) Get(ctx context.Context, viewer *models.StaffAccount, id uint) (*repository.DepartmentRow, error) {
	return findVisibleDepartment(ctx, s.store, viewer, id)
}

// Create tạo phòng ban; có leader_id thì đặt trưởng phòng (chuyển manager sang nếu đang ở phòng khác) cùng transaction.
func (s *DepartmentService) Create(ctx context.Context, req dto.DepartmentRequest) (*repository.DepartmentRow, error) {
	normalizeDepartment(&req)
	if err := validateDepartment(req); err != nil {
		return nil, err
	}
	department := &models.Department{Code: req.Code, Name: req.Name, Address: req.Address}
	var leaderChange *leaderChange
	err := s.store.Transaction(ctx, func(tx *repository.DepartmentStore) error {
		if err := rejectTakenCode(ctx, tx, req.Code, 0); err != nil {
			return err
		}
		if err := tx.Departments.Create(ctx, department); err != nil {
			return conflictOnDuplicate(err)
		}
		var err error
		leaderChange, err = changeLeader(ctx, tx, department, req.LeaderID)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.activity.Log(ctx, ActivityEntry{Action: models.ActionDepartmentCreate, EntityType: models.EntityDepartment,
		EntityID: department.ID, Description: fmt.Sprintf("Tạo phòng ban %s (%s)%s", department.Name, department.Code, leaderChange.describe())})
	leaderChange.logMove(ctx, s.activity, department)
	return s.store.Departments.Find(ctx, department.ID)
}

// Update sửa thông tin và trưởng phòng (PUT thay toàn bộ: leader_id null = bỏ trưởng phòng, người đó vẫn là thành viên).
// Khóa lạc quan: updated_at gửi lên phải khớp bản đang lưu (sửa ở nơi khác sau lúc đọc → 409).
func (s *DepartmentService) Update(ctx context.Context, id uint, full dto.UpdateDepartmentRequest) (*repository.DepartmentRow, error) {
	req := full.DepartmentRequest
	normalizeDepartment(&req)
	if err := validateDepartment(req); err != nil {
		return nil, err
	}
	if full.UpdatedAt == nil {
		return nil, apperr.Invalid("updated_at", "Thiếu thời điểm đã đọc phòng ban, vui lòng tải lại trang")
	}
	var department *models.Department
	var leaderChange *leaderChange
	err := s.store.Transaction(ctx, func(tx *repository.DepartmentStore) error {
		var err error
		if department, err = lockDepartment(ctx, tx, id); err != nil {
			return err
		}
		if !sameInstant(department.UpdatedAt, *full.UpdatedAt) {
			return apperr.Stale(msgDepartmentChanged)
		}
		if err := rejectTakenCode(ctx, tx, req.Code, id); err != nil {
			return err
		}
		department.Code, department.Name, department.Address = req.Code, req.Name, req.Address
		if err := tx.Departments.Update(ctx, department); err != nil {
			return conflictOnDuplicate(err)
		}
		leaderChange, err = changeLeader(ctx, tx, department, req.LeaderID)
		return err
	})
	if err != nil {
		return nil, err
	}
	invalidateCatalog(ctx, s.catalog)
	s.activity.Log(ctx, ActivityEntry{Action: models.ActionDepartmentUpdate, EntityType: models.EntityDepartment,
		EntityID: id, Description: fmt.Sprintf("Sửa phòng ban %s (%s)%s", department.Name, department.Code, leaderChange.describe())})
	leaderChange.logMove(ctx, s.activity, department)
	return s.store.Departments.Find(ctx, id)
}

// Delete xóa mềm phòng ban. Còn hồ sơ chưa trả kết quả của phòng, hoặc thành viên còn giữ hồ sơ chưa trả (hồ sơ phòng
// khác chuyển tới) → 409. Không còn thì cùng transaction: gỡ mọi thành viên (và phân công dịch vụ của họ), bỏ trống
// trưởng phòng, tắt dịch vụ của phòng (giữ dịch vụ, không nhận hồ sơ mới).
func (s *DepartmentService) Delete(ctx context.Context, id uint) error {
	var department *models.Department
	var detached []models.StaffAccount
	var deactivated int64
	err := s.store.Transaction(ctx, func(tx *repository.DepartmentStore) error {
		var err error
		if department, err = lockDepartment(ctx, tx, id); err != nil {
			return err
		}
		open, err := tx.Applications.CountUnreturnedByDepartment(ctx, id)
		if err != nil {
			return err
		}
		if open > 0 {
			return apperr.Conflict(fmt.Sprintf("Phòng ban còn %d hồ sơ chưa trả kết quả: xử lý xong (có thể tắt dịch vụ trước để không nhận hồ sơ mới) rồi mới xóa", open))
		}
		// Log theo danh sách DetachAll thực sự gỡ, không đọc thành viên trước: Delete chỉ khóa phòng ban, cán bộ có thể
		// đang được chuyển sang phòng khác cùng lúc.
		if detached, err = tx.Members.DetachAll(ctx, id); err != nil {
			return err
		}
		// Đếm SAU khi gỡ, như chuyển phòng cán bộ: DetachAll sửa dòng cán bộ nên chờ transaction chuyển hồ sơ đang khóa
		// người nhận (FOR SHARE) commit xong rồi mới đếm; chuyển hồ sơ tới sau thì thấy cán bộ đã hết phòng (422).
		ids := make([]uint, len(detached))
		for i, m := range detached {
			ids[i] = m.ID
		}
		held, err := tx.Applications.CountUnreturnedByAssignees(ctx, ids)
		if err != nil {
			return err
		}
		if held > 0 {
			return apperr.Conflict(fmt.Sprintf("Cán bộ của phòng còn giữ %d hồ sơ chưa trả kết quả: chuyển các hồ sơ này cho người khác rồi mới xóa", held))
		}
		if deactivated, err = tx.Departments.DeactivateServices(ctx, id); err != nil {
			return err
		}
		return tx.Departments.SoftDelete(ctx, id)
	})
	if err != nil {
		return err
	}
	invalidateCatalog(ctx, s.catalog)
	s.activity.Log(ctx, ActivityEntry{Action: models.ActionDepartmentDelete, EntityType: models.EntityDepartment, EntityID: id,
		Description: fmt.Sprintf("Xóa phòng ban %s (%s): gỡ %d cán bộ, tắt %d dịch vụ", department.Name, department.Code, len(detached), deactivated)})
	// Mỗi cán bộ bị gỡ một dòng staff.unassign: tra được lịch sử phòng ban của từng người.
	for _, m := range detached {
		s.activity.Log(ctx, ActivityEntry{Action: models.ActionStaffUnassign, EntityType: models.EntityStaffAccount, EntityID: m.ID,
			Description: fmt.Sprintf("Gỡ %s khỏi %s (%s) do xóa phòng ban", m.FullName, department.Name, department.Code)})
	}
	return nil
}
