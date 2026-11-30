package repository

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// lastActivitySQL là lần thao tác cuối của hồ sơ: dòng lịch sử mới nhất, chưa có thì lúc nộp.
const lastActivitySQL = "COALESCE((SELECT MAX(h.created_at) FROM application_histories h WHERE h.application_id = applications.id), " +
	"applications.submitted_at)"

// StaleApplicationRepository tìm hồ sơ tồn đọng cho digest buổi sáng và giữ dấu mốc digest_runs.
type StaleApplicationRepository struct {
	db *gorm.DB
}

func NewStaleApplicationRepository(db *gorm.DB) *StaleApplicationRepository {
	return &StaleApplicationRepository{db: db}
}

// Transaction chạy fn với repository gắn vào transaction: fn trả lỗi thì rollback toàn bộ.
func (r *StaleApplicationRepository) Transaction(ctx context.Context, fn func(tx *StaleApplicationRepository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(NewStaleApplicationRepository(tx))
	})
}

// DigestManager là manager nhận digest kèm tên phòng của họ.
type DigestManager struct {
	ID             uint
	Email          string
	FullName       string
	DepartmentID   uint
	DepartmentName string
}

// StaleApplication là một hồ sơ tồn đọng.
type StaleApplication struct {
	ID             uint
	Code           string
	ServiceName    string
	Status         models.StatusCode
	StatusName     string
	AssigneeName   string
	LastActivityAt time.Time
}

// ListDigestManagers trả manager đang hoạt động, chưa xóa, đã thuộc một phòng (theo id tăng dần).
func (r *StaleApplicationRepository) ListDigestManagers(ctx context.Context) ([]DigestManager, error) {
	var out []DigestManager
	err := r.db.WithContext(ctx).Table("staff_accounts").
		Select("staff_accounts.id, staff_accounts.email, staff_accounts.full_name, "+
			"staff_accounts.department_id, d.name AS department_name").
		Joins("JOIN departments d ON d.id = staff_accounts.department_id").
		Where("staff_accounts.role = ? AND staff_accounts.status = ? AND staff_accounts.deleted_at IS NULL "+
			"AND staff_accounts.department_id IS NOT NULL", models.RoleManager, models.AccountActive).
		Order("staff_accounts.id").Scan(&out).Error
	return out, err
}

// StaleInScope trả tối đa limit hồ sơ tồn đọng trong phạm vi của actor (cũ nhất trước) và tổng số hồ sơ tồn đọng đó.
// Tồn đọng: received / processing, chưa xóa mềm, lần thao tác cuối < cutoff (nghiêm ngặt: đúng cutoff chưa tính).
func (r *StaleApplicationRepository) StaleInScope(ctx context.Context, actor ScopeActor, cutoff time.Time,
	limit int) ([]StaleApplication, int64, error) {
	base := func() *gorm.DB {
		return r.db.WithContext(ctx).Table("applications").Scopes(ApplicationScope(actor)).
			Where("applications.status IN ?", []models.StatusCode{models.StatusReceived, models.StatusProcessing}).
			Where(lastActivitySQL+" < ?", cutoff)
	}
	var total int64
	if err := base().Count(&total).Error; err != nil || total == 0 {
		return nil, total, err
	}
	var items []StaleApplication
	err := base().
		Select("applications.id, applications.code, st.name AS service_name, applications.status, " +
			"s.name AS status_name, COALESCE(a.full_name, '') AS assignee_name, " + lastActivitySQL + " AS last_activity_at").
		Joins("JOIN service_types st ON st.id = applications.service_type_id").
		Joins("JOIN application_statuses s ON s.code = applications.status").
		Joins("LEFT JOIN staff_accounts a ON a.id = applications.assignee_id").
		Order("last_activity_at, applications.id").Limit(limit).Scan(&items).Error
	return items, total, err
}

// SetStatementTimeout đặt statement_timeout cho transaction hiện tại (SET LOCAL: hết transaction là hết hiệu lực).
func (r *StaleApplicationRepository) SetStatementTimeout(ctx context.Context, timeout string) error {
	return r.db.WithContext(ctx).Exec("SET LOCAL statement_timeout = '" + timeout + "'").Error
}

// ClaimRun chèn dấu mốc của runDate ("2006-01-02"); false = đã có lượt khác giữ ngày này. Gọi trong Transaction: dòng
// chỉ tồn tại khi transaction commit, bên tranh chấp chờ trên khóa dòng tới khi bên giữ commit / rollback.
func (r *StaleApplicationRepository) ClaimRun(ctx context.Context, runDate string) (bool, error) {
	res := r.db.WithContext(ctx).Exec("INSERT INTO digest_runs (run_date) VALUES (?) ON CONFLICT DO NOTHING", runDate)
	return res.RowsAffected == 1, res.Error
}

// FinishRun ghi số manager / hồ sơ của lượt chạy vào dấu mốc.
func (r *StaleApplicationRepository) FinishRun(ctx context.Context, runDate string, managers, items int) error {
	return r.db.WithContext(ctx).Exec("UPDATE digest_runs SET manager_count = ?, item_count = ? WHERE run_date = ?",
		managers, items, runDate).Error
}

// RunExists cho biết ngày runDate đã có dấu mốc chưa.
func (r *StaleApplicationRepository) RunExists(ctx context.Context, runDate string) (bool, error) {
	var n int64
	err := r.db.WithContext(ctx).Table("digest_runs").Where("run_date = ?", runDate).Count(&n).Error
	return n > 0, err
}
