package repository

import (
	"context"
	"strings"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// ChatContactRow là cán bộ có thể nhắn tin kèm tên phòng ban (nil khi chưa thuộc phòng nào).
type ChatContactRow struct {
	ID             uint
	FullName       string
	Email          string
	Role           models.StaffRole
	DepartmentName *string
}

// ListContacts trả tối đa limit cán bộ đang hoạt động, chưa xóa, mọi vai trò, trừ exceptID; q (đã trim, rỗng = tất cả)
// tìm theo họ tên hoặc email, không phân biệt hoa thường. Theo họ tên.
func (r *ChatRepository) ListContacts(ctx context.Context, exceptID uint, q string, limit int) ([]ChatContactRow, error) {
	db := r.db.WithContext(ctx).Table("staff_accounts s").
		Select("s.id, s.full_name, s.email, s.role, d.name AS department_name").
		Joins("LEFT JOIN departments d ON d.id = s.department_id").
		Where("s.deleted_at IS NULL AND s.status = ? AND s.id <> ?", models.AccountActive, exceptID)
	if q = strings.TrimSpace(q); q != "" {
		p := containsPattern(q)
		db = db.Where("(s.full_name ILIKE ? OR s.email ILIKE ?)", p, p)
	}
	var rows []ChatContactRow
	err := db.Order("s.full_name, s.id").Limit(limit).Scan(&rows).Error
	return rows, err
}
