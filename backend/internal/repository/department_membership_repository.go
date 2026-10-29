package repository

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// DepartmentMembershipRepository đọc / ghi thành viên phòng ban (staff_accounts.department_id) và các tham chiếu phải
// dọn khi cán bộ rời phòng (service_assignments).
type DepartmentMembershipRepository struct {
	db *gorm.DB
}

func NewDepartmentMembershipRepository(db *gorm.DB) *DepartmentMembershipRepository {
	return &DepartmentMembershipRepository{db: db}
}

// MemberRow là một thành viên kèm vai trò trưởng phòng và số hồ sơ chưa đóng đang giữ.
type MemberRow struct {
	ID               uint
	FullName         string
	Email            string
	Role             models.StaffRole
	Status           models.AccountStatus
	IsLeader         bool
	OpenApplications int64
}

// CandidateRow là cán bộ có thể thêm vào phòng ban, kèm phòng hiện tại (nếu có) để báo "sẽ chuyển".
type CandidateRow struct {
	ID             uint
	FullName       string
	Email          string
	Role           models.StaffRole
	Status         models.AccountStatus
	DepartmentID   *uint
	DepartmentName *string
}

// MaxCandidates giới hạn số ứng viên mỗi lần tìm (ô chọn trên UI).
const MaxCandidates = 20

// Members trả thành viên (chưa xóa) của phòng ban: trưởng phòng trước, rồi theo họ tên.
func (r *DepartmentMembershipRepository) Members(ctx context.Context, departmentID uint) ([]MemberRow, error) {
	var rows []MemberRow
	err := r.db.WithContext(ctx).Model(&models.StaffAccount{}).
		Select(`staff_accounts.id, staff_accounts.full_name, staff_accounts.email, staff_accounts.role, staff_accounts.status,
			d.leader_id IS NOT NULL AS is_leader,
			(SELECT count(*) FROM applications a WHERE a.assignee_id = staff_accounts.id
				AND a.returned_at IS NULL AND a.deleted_at IS NULL) AS open_applications`).
		Joins("LEFT JOIN departments d ON d.leader_id = staff_accounts.id AND d.id = staff_accounts.department_id AND d.deleted_at IS NULL").
		Where("staff_accounts.department_id = ?", departmentID).
		Order("is_leader DESC, staff_accounts.full_name").Scan(&rows).Error
	return rows, err
}

// Candidates tìm staff / manager chưa xóa không thuộc phòng ban này (tên hoặc email chứa q); role rỗng = cả hai.
func (r *DepartmentMembershipRepository) Candidates(ctx context.Context, departmentID uint, q string,
	role models.StaffRole) ([]CandidateRow, error) {
	query := r.db.WithContext(ctx).Model(&models.StaffAccount{}).
		Select(`staff_accounts.id, staff_accounts.full_name, staff_accounts.email, staff_accounts.role, staff_accounts.status,
			staff_accounts.department_id, d.name AS department_name`).
		Joins("LEFT JOIN departments d ON d.id = staff_accounts.department_id AND d.deleted_at IS NULL").
		Where("staff_accounts.role IN ?", []models.StaffRole{models.RoleStaff, models.RoleManager}).
		Where("staff_accounts.department_id IS NULL OR staff_accounts.department_id <> ?", departmentID)
	if role != "" {
		query = query.Where("staff_accounts.role = ?", role)
	}
	if q != "" {
		pattern := containsPattern(q)
		query = query.Where("staff_accounts.full_name ILIKE ? OR staff_accounts.email ILIKE ?", pattern, pattern)
	}
	var rows []CandidateRow
	err := query.Order("staff_accounts.full_name").Limit(MaxCandidates).Scan(&rows).Error
	return rows, err
}

// LockStaff đọc cán bộ chưa xóa và khóa dòng tới hết transaction; không có thì ErrNotFound.
func (r *DepartmentMembershipRepository) LockStaff(ctx context.Context, staffID uint) (*models.StaffAccount, error) {
	var s models.StaffAccount
	err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", staffID).Take(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// SetDepartment đặt phòng ban của cán bộ (nil = không thuộc phòng nào).
func (r *DepartmentMembershipRepository) SetDepartment(ctx context.Context, staffID uint, departmentID *uint) error {
	return r.db.WithContext(ctx).Model(&models.StaffAccount{}).Where("id = ?", staffID).
		Update("department_id", departmentID).Error
}

// DeleteServiceAssignments xóa phân công dịch vụ của cán bộ (dịch vụ thuộc phòng cũ, không còn phụ trách được).
func (r *DepartmentMembershipRepository) DeleteServiceAssignments(ctx context.Context, staffID uint) error {
	return r.db.WithContext(ctx).Where("staff_account_id = ?", staffID).Delete(&models.ServiceAssignment{}).Error
}

// DetachAll gỡ mọi thành viên (chưa xóa) khỏi phòng ban cùng phân công dịch vụ của họ; trả đúng những cán bộ được gỡ
// (chỉ nạp id, full_name) lấy từ RETURNING chứ không đọc trước: người vừa được chuyển sang phòng khác cùng lúc
// (UPDATE bỏ qua dòng đó) không có trong kết quả.
func (r *DepartmentMembershipRepository) DetachAll(ctx context.Context, departmentID uint) ([]models.StaffAccount, error) {
	var detached []models.StaffAccount
	if err := r.db.WithContext(ctx).Model(&detached).
		Clauses(clause.Returning{Columns: []clause.Column{{Name: "id"}, {Name: "full_name"}}}).
		Where("department_id = ?", departmentID).Update("department_id", nil).Error; err != nil {
		return nil, err
	}
	if len(detached) == 0 {
		return nil, nil
	}
	ids := make([]uint, len(detached))
	for i, s := range detached {
		ids[i] = s.ID
	}
	if err := r.db.WithContext(ctx).Where("staff_account_id IN ?", ids).Delete(&models.ServiceAssignment{}).Error; err != nil {
		return nil, err
	}
	return detached, nil
}
