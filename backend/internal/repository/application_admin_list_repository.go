package repository

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
)

// Tab của danh sách hồ sơ phía cán bộ.
const (
	TabHolding = "holding" // tôi đang giữ, chưa trả kết quả
	TabHandled = "handled" // tôi từng thao tác, nay không còn giữ hoặc đã trả kết quả
	TabAll     = "all"     // toàn bộ phạm vi (manager / super admin)
)

// AdminApplicationFilter là bộ lọc danh sách đã được service kiểm. Zero = không lọc. FromAt tính từ (gồm), ToBefore
// tính tới (không gồm) trên submitted_at.
type AdminApplicationFilter struct {
	Tab           string
	Status        models.StatusCode
	ServiceTypeID uint
	AssigneeID    uint
	CitizenQ      string
	FromAt        *time.Time
	ToBefore      *time.Time
}

// AdminApplicationRow là một dòng danh sách: tên dịch vụ / người nộp / phòng ban lấy cả khi đã xóa mềm (JOIN thô).
// ReceivedAt chỉ có ở tab holding; Last* chỉ có ở tab handled.
type AdminApplicationRow struct {
	ID                uint
	Code              string
	ServiceTypeID     uint
	ServiceName       string
	CitizenID         uint
	CitizenName       string
	DepartmentName    string
	Status            models.StatusCode
	StatusName        string
	SubmittedAt       time.Time
	ReturnedAt        *time.Time
	AssigneeID        *uint
	AssigneeName      *string
	IsNew             bool
	ReceivedAt        *time.Time
	LastAction        *string
	LastRecipientID   *uint
	LastRecipientName *string
	LastActionAt      *time.Time
}

const adminRowColumns = "applications.id, applications.code, applications.service_type_id, service_types.name AS service_name, " +
	"applications.citizen_id, citizens.full_name AS citizen_name, departments.name AS department_name, applications.status, " +
	"application_statuses.name AS status_name, applications.submitted_at, applications.returned_at, applications.assignee_id, " +
	"assignee.full_name AS assignee_name, " +
	"(applications.assignee_id = ? AND applications.assignee_seen_at IS NULL AND applications.returned_at IS NULL) AS is_new"

// receivedAtExpr: lúc tôi nhận hồ sơ = dòng history gần nhất có recipient_id = tôi, không có thì lúc nộp.
const receivedAtExpr = "COALESCE((SELECT max(rh.created_at) FROM application_histories rh " +
	"WHERE rh.application_id = applications.id AND rh.recipient_id = ?), applications.submitted_at)"

// lastActionJoin: thao tác cuối của tôi trên hồ sơ (LATERAL, docs/database-erd.md mục 4), id lớn hơn thắng khi hòa giờ.
const lastActionJoin = "JOIN LATERAL (SELECT lh.action, lh.recipient_id, lh.created_at FROM application_histories lh " +
	"WHERE lh.application_id = applications.id AND lh.staff_account_id = ? ORDER BY lh.created_at DESC, lh.id DESC LIMIT 1) lm ON true"

// AdminList trả một trang hồ sơ trong phạm vi của a theo tab và bộ lọc, kèm tổng số dòng khớp. Một truy vấn đếm và một
// truy vấn đọc, mọi tên lấy bằng JOIN (không N+1).
func (r *ApplicationRepository) AdminList(ctx context.Context, a ScopeActor, f AdminApplicationFilter,
	p pagination.Page) ([]AdminApplicationRow, int64, error) {
	base := func() *gorm.DB { return r.adminListBase(ctx, a, f) }
	var total int64
	if err := base().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	cols, args, order := adminRowColumns, []any{a.ID}, "applications.submitted_at DESC, applications.id DESC"
	q := base()
	switch f.Tab {
	case TabHolding:
		cols += ", " + receivedAtExpr + " AS received_at"
		args = append(args, a.ID)
		order = "received_at DESC, applications.id DESC"
	case TabHandled:
		cols += ", lm.action AS last_action, lm.recipient_id AS last_recipient_id, rcp.full_name AS last_recipient_name, " +
			"lm.created_at AS last_action_at"
		q = q.Joins(lastActionJoin, a.ID).Joins("LEFT JOIN staff_accounts rcp ON rcp.id = lm.recipient_id")
		order = "lm.created_at DESC, applications.id DESC"
	}
	var rows []AdminApplicationRow
	err := pagination.Apply(q.Select(cols, args...).Order(order), p).Scan(&rows).Error
	return rows, total, err
}

// AdminStatusCounts đếm hồ sơ theo trạng thái bằng một câu GROUP BY trên đúng tập dòng của AdminList (cùng phạm vi,
// tab, bộ lọc), nên số của mỗi trạng thái bằng total của danh sách cùng tab + status. Trạng thái không có hồ sơ thì
// vắng trong map (đọc ra 0).
func (r *ApplicationRepository) AdminStatusCounts(ctx context.Context, a ScopeActor,
	f AdminApplicationFilter) (map[models.StatusCode]int64, error) {
	var rows []struct {
		Status models.StatusCode
		Total  int64
	}
	err := r.adminListBase(ctx, a, f).Select("applications.status, count(*) AS total").
		Group("applications.status").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	counts := make(map[models.StatusCode]int64, len(rows))
	for _, row := range rows {
		counts[row.Status] = row.Total
	}
	return counts, nil
}

// adminListBase dựng phần chung (JOIN, phạm vi, tab, bộ lọc); dựng mới mỗi lần vì Count rồi đọc trên cùng *gorm.DB
// mang theo trạng thái của lần trước.
func (r *ApplicationRepository) adminListBase(ctx context.Context, a ScopeActor, f AdminApplicationFilter) *gorm.DB {
	q := r.db.WithContext(ctx).Model(&models.Application{}).Scopes(ApplicationScope(a)).
		Joins("JOIN service_types ON service_types.id = applications.service_type_id").
		Joins("JOIN application_statuses ON application_statuses.code = applications.status").
		Joins("JOIN citizens ON citizens.id = applications.citizen_id").
		Joins("JOIN departments ON departments.id = applications.department_id").
		Joins("LEFT JOIN staff_accounts assignee ON assignee.id = applications.assignee_id")
	switch f.Tab {
	case TabHolding:
		q = q.Where("applications.assignee_id = ? AND applications.returned_at IS NULL", a.ID)
	case TabHandled:
		// Hồ sơ đã trả mà tôi còn giữ cũng là việc đã xong; EXISTS giữ cho JOIN LATERAL thao tác cuối luôn có dòng.
		q = q.Where("(applications.assignee_id IS DISTINCT FROM ? OR applications.returned_at IS NOT NULL) AND EXISTS "+
			"(SELECT 1 FROM application_histories mh WHERE mh.application_id = applications.id AND mh.staff_account_id = ?)",
			a.ID, a.ID)
	}
	if f.Status != "" {
		q = q.Where("applications.status = ?", f.Status)
	}
	if f.ServiceTypeID != 0 {
		q = q.Where("applications.service_type_id = ?", f.ServiceTypeID)
	}
	if f.AssigneeID != 0 {
		q = q.Where("applications.assignee_id = ?", f.AssigneeID)
	}
	if f.CitizenQ != "" {
		// f_unaccent (không phải unaccent) để khớp index GIN trigram của migration 000009.
		pattern := containsPattern(f.CitizenQ)
		q = q.Where("(f_unaccent(citizens.full_name) ILIKE f_unaccent(?) OR citizens.email ILIKE ? OR citizens.citizen_id_number ILIKE ?)",
			pattern, pattern, pattern)
	}
	if f.FromAt != nil {
		q = q.Where("applications.submitted_at >= ?", *f.FromAt)
	}
	if f.ToBefore != nil {
		q = q.Where("applications.submitted_at < ?", *f.ToBefore)
	}
	return q
}
