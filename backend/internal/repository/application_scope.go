package repository

import (
	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// ScopeActor là cán bộ mà phạm vi hồ sơ được tính cho (vai trò và phòng ban đọc lại từ DB ở request này).
type ScopeActor struct {
	ID           uint
	Role         models.StaffRole
	DepartmentID *uint
}

// touchedByMe: tôi từng thao tác hoặc từng được nhận hồ sơ này (hồ sơ đã chuyển đi vẫn xem được).
const touchedByMe = "EXISTS (SELECT 1 FROM application_histories sh WHERE sh.application_id = applications.id " +
	"AND (sh.staff_account_id = ? OR sh.recipient_id = ?))"

// ApplicationScope là phạm vi hồ sơ cán bộ a được xem, viết một lần cho list / chi tiết / tải tài liệu / đánh dấu đã
// xem (phase 16–17 dùng lại). Dùng trên truy vấn có bảng applications (không alias). Hồ sơ đã xóa mềm luôn bị loại
// (ghi tường minh, vì truy vấn bắt đầu từ bảng khác không có điều kiện xóa mềm tự động của GORM).
//
//   - super_admin: mọi hồ sơ.
//   - manager: hồ sơ của phòng mình, hồ sơ đang ở cán bộ phòng mình, hồ sơ tôi đang giữ / từng thao tác / từng nhận.
//     Manager chưa thuộc phòng nào chỉ còn các phần "tôi".
//   - staff: hồ sơ tôi đang giữ / từng thao tác / từng nhận.
//
// Ngoài phạm vi thì người gọi coi như không có hồ sơ (ErrNotFound → 404).
func ApplicationScope(a ScopeActor) func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		db = db.Where("applications.deleted_at IS NULL")
		if a.Role == models.RoleSuperAdmin {
			return db
		}
		mine := "applications.assignee_id = ? OR " + touchedByMe
		if a.Role == models.RoleManager && a.DepartmentID != nil {
			// Sub-select cố ý gồm cả cán bộ đã xóa mềm: hồ sơ còn lại của họ vẫn hiện cho manager phòng.
			return db.Where("(applications.department_id = ? OR applications.assignee_id IN "+
				"(SELECT ds.id FROM staff_accounts ds WHERE ds.department_id = ?) OR "+mine+")",
				*a.DepartmentID, *a.DepartmentID, a.ID, a.ID, a.ID)
		}
		return db.Where("("+mine+")", a.ID, a.ID, a.ID)
	}
}
