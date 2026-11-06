package repository

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// ExportBatchSize là số dòng mỗi lần đọc khi export: đủ lớn để ít truy vấn, đủ nhỏ để không giữ nhiều RAM.
const ExportBatchSize = 500

// ExportRepository đọc từng lô theo keyset id cho export CSV. Mỗi lô là một truy vấn riêng (không transaction dài),
// nên export lớn không giữ kết nối hay khóa. Bản ghi xóa mềm không bao giờ có mặt.
type ExportRepository struct{ db *gorm.DB }

func NewExportRepository(db *gorm.DB) *ExportRepository { return &ExportRepository{db: db} }

// CitizenExportRow là một công dân kèm số hồ sơ chưa xóa mềm. Không có mật khẩu.
type CitizenExportRow struct {
	ID               uint
	CitizenIDNumber  string
	FullName         string
	DateOfBirth      time.Time
	Gender           string
	Phone            string
	Email            string
	PermanentAddress string
	Address          string
	Status           string
	SubmittedCount   int64
	CreatedAt        *time.Time
}

const citizenExportColumns = "citizens.id, citizens.citizen_id_number, citizens.full_name, citizens.date_of_birth, " +
	"citizens.gender, COALESCE(citizens.phone, '') AS phone, citizens.email, citizens.permanent_address, " +
	"COALESCE(citizens.address, '') AS address, citizens.status, citizens.created_at, " +
	"(SELECT count(*) FROM applications ap WHERE ap.citizen_id = citizens.id AND ap.deleted_at IS NULL) AS submitted_count"

// Citizens trả tối đa limit công dân chưa xóa có id > afterID, tăng dần theo id.
func (r *ExportRepository) Citizens(ctx context.Context, afterID uint, limit int) ([]CitizenExportRow, error) {
	var rows []CitizenExportRow
	err := r.db.WithContext(ctx).Model(&models.Citizen{}).Select(citizenExportColumns).
		Where("citizens.id > ?", afterID).Order("citizens.id").Limit(limit).Scan(&rows).Error
	return rows, err
}

// StaffExportRow là một tài khoản cán bộ (cả super_admin) kèm mã / tên phòng; trống nếu chưa có phòng. Không có mật khẩu.
type StaffExportRow struct {
	ID             uint
	Email          string
	FullName       string
	Phone          string
	Address        string
	Role           string
	Status         string
	DepartmentCode string
	DepartmentName string
	CreatedAt      *time.Time
}

const staffExportColumns = "staff_accounts.id, staff_accounts.email, staff_accounts.full_name, " +
	"COALESCE(staff_accounts.phone, '') AS phone, COALESCE(staff_accounts.address, '') AS address, staff_accounts.role, " +
	"staff_accounts.status, COALESCE(departments.code, '') AS department_code, COALESCE(departments.name, '') AS department_name, " +
	"staff_accounts.created_at"

// Staff trả tối đa limit cán bộ chưa xóa có id > afterID, tăng dần theo id. Tên phòng lấy cả khi phòng đã xóa mềm.
func (r *ExportRepository) Staff(ctx context.Context, afterID uint, limit int) ([]StaffExportRow, error) {
	var rows []StaffExportRow
	err := r.db.WithContext(ctx).Model(&models.StaffAccount{}).
		Joins("LEFT JOIN departments ON departments.id = staff_accounts.department_id").
		Select(staffExportColumns).Where("staff_accounts.id > ?", afterID).Order("staff_accounts.id").Limit(limit).
		Scan(&rows).Error
	return rows, err
}
