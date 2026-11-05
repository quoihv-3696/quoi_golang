package repository

import (
	"context"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// AdminApplicationDetail là chi tiết hồ sơ phía cán bộ: ApplicationDetail cộng người nộp, người đang giữ và tên mọi
// cán bộ có trong lịch sử (StaffNames, kể cả cán bộ đã xóa mềm).
type AdminApplicationDetail struct {
	ApplicationDetail
	CitizenName     string
	CitizenIDNumber string
	CitizenPhone    string
	CitizenEmail    string
	AssigneeName    *string
	// AssigneeDepartmentID là phòng hiện tại của người đang giữ (nil khi chưa giao hoặc người giữ không thuộc phòng nào).
	AssigneeDepartmentID *uint
	StaffNames           map[uint]string `gorm:"-"`
}

// FindAdminDetail đọc chi tiết hồ sơ id trong phạm vi của a; ngoài phạm vi / đã xóa / không có → ErrNotFound. JOIN thô
// để người nộp, dịch vụ, phòng ban đã xóa mềm vẫn cho tên (hồ sơ cũ vẫn đọc được).
func (r *ApplicationRepository) FindAdminDetail(ctx context.Context, a ScopeActor, id uint) (*AdminApplicationDetail, error) {
	var d AdminApplicationDetail
	res := r.db.WithContext(ctx).Model(&models.Application{}).Scopes(ApplicationScope(a)).
		Select("applications.*, application_statuses.name AS status_name, service_types.code AS service_code, "+
			"service_types.name AS service_name, departments.name AS department_name, departments.address AS department_address, "+
			"citizens.full_name AS citizen_name, citizens.citizen_id_number AS citizen_id_number, citizens.phone AS citizen_phone, "+
			"citizens.email AS citizen_email, assignee.full_name AS assignee_name, assignee.department_id AS assignee_department_id").
		Joins("JOIN application_statuses ON application_statuses.code = applications.status").
		Joins("JOIN service_types ON service_types.id = applications.service_type_id").
		Joins("JOIN departments ON departments.id = applications.department_id").
		Joins("JOIN citizens ON citizens.id = applications.citizen_id").
		Joins("LEFT JOIN staff_accounts assignee ON assignee.id = applications.assignee_id").
		Where("applications.id = ?", id).Limit(1).Scan(&d)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, ErrNotFound
	}
	if err := r.loadDetailChildren(ctx, &d.ApplicationDetail); err != nil {
		return nil, err
	}
	names, err := r.staffNames(ctx, d.Histories)
	if err != nil {
		return nil, err
	}
	d.StaffNames = names
	return &d, nil
}

// staffNames đọc họ tên mọi cán bộ (người thao tác, người nhận) trong lịch sử bằng một truy vấn, kể cả đã xóa mềm.
func (r *ApplicationRepository) staffNames(ctx context.Context, histories []models.ApplicationHistory) (map[uint]string, error) {
	seen := map[uint]bool{}
	var ids []uint
	for _, h := range histories {
		for _, id := range []*uint{h.StaffAccountID, h.RecipientID} {
			if id != nil && !seen[*id] {
				seen[*id] = true
				ids = append(ids, *id)
			}
		}
	}
	names := map[uint]string{}
	if len(ids) == 0 {
		return names, nil
	}
	var staff []models.StaffAccount
	if err := r.db.WithContext(ctx).Unscoped().Select("id", "full_name").Where("id IN ?", ids).Find(&staff).Error; err != nil {
		return nil, err
	}
	for _, s := range staff {
		names[s.ID] = s.FullName
	}
	return names, nil
}

// FindInScope đọc hồ sơ id nếu nằm trong phạm vi của a; ngoài phạm vi / đã xóa / không có → ErrNotFound.
func (r *ApplicationRepository) FindInScope(ctx context.Context, a ScopeActor, id uint) (*models.Application, error) {
	var app models.Application
	err := r.db.WithContext(ctx).Scopes(ApplicationScope(a)).Where("applications.id = ?", id).Take(&app).Error
	return &app, asErrNotFound(err)
}

// FindDocumentInScope đọc tài liệu docID của hồ sơ appID trong phạm vi của a; sai hồ sơ / ngoài phạm vi / không có → ErrNotFound.
func (r *ApplicationRepository) FindDocumentInScope(ctx context.Context, a ScopeActor, appID, docID uint) (*models.ApplicationDocument, error) {
	var doc models.ApplicationDocument
	err := r.db.WithContext(ctx).
		Joins("JOIN applications ON applications.id = application_documents.application_id").Scopes(ApplicationScope(a)).
		Where("application_documents.id = ? AND application_documents.application_id = ?", docID, appID).
		Take(&doc).Error
	return &doc, asErrNotFound(err)
}

// MarkSeen ghi lúc xem lần đầu cho hồ sơ id, chỉ khi staffID đang giữ và chưa xem (gọi lại / người khác gọi: không đổi,
// không lỗi). Không đụng updated_at vì đây là trạng thái hiển thị chứ không phải sửa hồ sơ.
func (r *ApplicationRepository) MarkSeen(ctx context.Context, staffID, id uint) error {
	return r.db.WithContext(ctx).Model(&models.Application{}).
		Where("id = ? AND assignee_id = ? AND assignee_seen_at IS NULL", id, staffID).
		UpdateColumn("assignee_seen_at", gorm.Expr("now()")).Error
}

// ResetAssigneeSeen đặt lại "chưa xem" để người đang giữ thấy hồ sơ là mới (nộp bổ sung, chuyển hồ sơ).
func (r *ApplicationRepository) ResetAssigneeSeen(ctx context.Context, id uint) error {
	return r.db.WithContext(ctx).Model(&models.Application{}).Where("id = ?", id).
		UpdateColumn("assignee_seen_at", nil).Error
}

// CountUnseen đếm hồ sơ cán bộ staffID đang giữ mà chưa xem, chưa trả kết quả, chưa xóa (badge "Hồ sơ").
func (r *ApplicationRepository) CountUnseen(ctx context.Context, staffID uint) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&models.Application{}).
		Where("assignee_id = ? AND assignee_seen_at IS NULL AND returned_at IS NULL", staffID).Count(&n).Error
	return n, err
}

// SoftDelete xóa mềm hồ sơ id (giữ tài liệu, lịch sử, thông báo).
func (r *ApplicationRepository) SoftDelete(ctx context.Context, id uint) error {
	return r.db.WithContext(ctx).Delete(&models.Application{}, id).Error
}
