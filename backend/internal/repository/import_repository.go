package repository

import (
	"context"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// importBatchSize là số dòng mỗi câu INSERT khi import: 5000 dòng × ~15 cột vẫn dưới giới hạn 65535 tham số của pgx.
const importBatchSize = 500

// ImportRepository gom truy vấn của import CSV: tra mã tham chiếu và kiểm trùng theo lô (mỗi khóa một truy vấn IN,
// chỉ bản ghi chưa xóa như partial unique index), rồi ghi theo lô trong một transaction.
type ImportRepository struct {
	db *gorm.DB
	// Departments / Categories để khóa FOR SHARE các bản ghi được tham chiếu (cùng hàm với form tạo thủ công).
	Departments *DepartmentRepository
	Categories  *ServiceCategoryRepository
}

func NewImportRepository(db *gorm.DB) *ImportRepository {
	return &ImportRepository{db: db, Departments: NewDepartmentRepository(db), Categories: NewServiceCategoryRepository(db)}
}

// Transaction chạy fn với một ImportRepository gắn vào transaction: fn trả lỗi thì rollback toàn bộ.
func (r *ImportRepository) Transaction(ctx context.Context, fn func(tx *ImportRepository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(NewImportRepository(tx))
	})
}

// CitizenKeys là các khóa unique của công dân (CCCD, email chữ thường, SĐT) đã thuộc tài khoản chưa xóa.
type CitizenKeys struct {
	IDNumbers map[string]bool
	Emails    map[string]bool
	Phones    map[string]bool
}

// TakenCitizenKeys trả khóa nào trong ba danh sách đã có người dùng; emails phải là chữ thường.
func (r *ImportRepository) TakenCitizenKeys(ctx context.Context, idNumbers, emails, phones []string) (CitizenKeys, error) {
	var (
		keys CitizenKeys
		err  error
	)
	if keys.IDNumbers, err = r.taken(ctx, &models.Citizen{}, "citizen_id_number", idNumbers); err != nil {
		return keys, err
	}
	if keys.Emails, err = r.taken(ctx, &models.Citizen{}, "lower(email)", emails); err != nil {
		return keys, err
	}
	keys.Phones, err = r.taken(ctx, &models.Citizen{}, "phone", phones)
	return keys, err
}

// TakenStaffEmails trả email (chữ thường) đã thuộc cán bộ chưa xóa.
func (r *ImportRepository) TakenStaffEmails(ctx context.Context, emails []string) (map[string]bool, error) {
	return r.taken(ctx, &models.StaffAccount{}, "lower(email)", emails)
}

// TakenDepartmentCodes trả mã phòng ban (chữ thường) đã thuộc phòng ban chưa xóa.
func (r *ImportRepository) TakenDepartmentCodes(ctx context.Context, codes []string) (map[string]bool, error) {
	return r.taken(ctx, &models.Department{}, "lower(code)", codes)
}

// TakenServiceCodes trả mã dịch vụ (chữ thường) đã thuộc dịch vụ chưa xóa.
func (r *ImportRepository) TakenServiceCodes(ctx context.Context, codes []string) (map[string]bool, error) {
	return r.taken(ctx, &models.ServiceType{}, "lower(code)", codes)
}

// DepartmentIDsByCode đổi mã phòng ban (chữ thường) thành id, chỉ phòng ban chưa xóa.
func (r *ImportRepository) DepartmentIDsByCode(ctx context.Context, codes []string) (map[string]uint, error) {
	return r.idsByCode(ctx, &models.Department{}, codes)
}

// CategoryIDsByCode đổi mã nhóm dịch vụ (chữ thường) thành id, chỉ nhóm chưa xóa.
func (r *ImportRepository) CategoryIDsByCode(ctx context.Context, codes []string) (map[string]uint, error) {
	return r.idsByCode(ctx, &models.ServiceCategory{}, codes)
}

// CreateBatch ghi rows (slice các model) theo lô. rows là any vì GORM nhận slice của mọi model; ErrDuplicate khi vướng
// unique index (request khác vừa ghi trùng sau lúc kiểm).
func (r *ImportRepository) CreateBatch(ctx context.Context, rows any) error {
	return duplicateErr(r.db.WithContext(ctx).CreateInBatches(rows, importBatchSize).Error)
}

// taken trả tập giá trị của biểu thức expr (vd. lower(email)) trong values mà bảng của model đã có. Model có DeletedAt
// nên GORM tự loại bản ghi đã xóa.
func (r *ImportRepository) taken(ctx context.Context, model any, expr string, values []string) (map[string]bool, error) {
	set := map[string]bool{}
	if len(values) == 0 {
		return set, nil
	}
	var found []string
	if err := r.db.WithContext(ctx).Model(model).Where(expr+" IN ?", values).Pluck(expr, &found).Error; err != nil {
		return nil, err
	}
	for _, v := range found {
		set[v] = true
	}
	return set, nil
}

type idCode struct {
	ID   uint
	Code string
}

func (r *ImportRepository) idsByCode(ctx context.Context, model any, codes []string) (map[string]uint, error) {
	ids := map[string]uint{}
	if len(codes) == 0 {
		return ids, nil
	}
	var rows []idCode
	if err := r.db.WithContext(ctx).Model(model).Select("id, lower(code) AS code").
		Where("lower(code) IN ?", codes).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		ids[row.Code] = row.ID
	}
	return ids, nil
}
