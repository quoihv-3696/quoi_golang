package services

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/formschema"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

const (
	msgServiceNotFound = "Không tìm thấy dịch vụ"
	msgServiceCodeUsed = "Mã dịch vụ đã được dùng"
	msgServiceChanged  = "Dịch vụ vừa được sửa ở nơi khác, vui lòng tải lại trang rồi sửa lại"
	msgServiceMoved    = "Dịch vụ vừa được chuyển sang phòng ban khác, vui lòng tải lại trang"

	maxServiceNameLen     = 255
	maxServiceTextLen     = 5000
	maxProcessingTimeDays = 365
	maxServiceFee         = 1_000_000_000
)

// normalizeServiceType bỏ khoảng trắng thừa; mô tả / ghi chú rỗng lưu NULL; form_fields chuẩn hóa (nil thành []).
func normalizeServiceType(req *dto.ServiceTypeRequest) {
	req.Code = strings.TrimSpace(req.Code)
	req.Name = strings.TrimSpace(req.Name)
	req.Description = trimOptional(req.Description)
	req.Requirements = trimOptional(req.Requirements)
	req.FormFields = formschema.Normalize(req.FormFields)
}

// validateServiceType kiểm từng trường (kể cả từng thuộc tính của form_fields), báo mọi lỗi cùng lúc (422). Nhóm /
// phòng ban có tồn tại không thì kiểm trong transaction (lockServiceReferences).
func validateServiceType(req dto.ServiceTypeRequest) error {
	fields := map[string]string{}
	if reason := checkCode(req.Code, "Mã dịch vụ"); reason != "" {
		fields["code"] = reason
	}
	if reason := checkRequiredText(req.Name, "Tên dịch vụ", maxServiceNameLen); reason != "" {
		fields["name"] = reason
	}
	if reason := checkOptionalText(req.Description, "Mô tả", maxServiceTextLen); reason != "" {
		fields["description"] = reason
	}
	if reason := checkOptionalText(req.Requirements, "Ghi chú hồ sơ", maxServiceTextLen); reason != "" {
		fields["requirements"] = reason
	}
	if req.CategoryID == 0 {
		fields["category_id"] = "Chọn nhóm dịch vụ"
	}
	if req.DepartmentID == 0 {
		fields["department_id"] = "Chọn phòng ban tiếp nhận"
	}
	if req.ProcessingTimeDays < 1 || req.ProcessingTimeDays > maxProcessingTimeDays {
		fields["processing_time_days"] = fmt.Sprintf("Thời hạn xử lý phải từ 1 đến %d ngày", maxProcessingTimeDays)
	}
	if req.Fee < 0 || req.Fee > maxServiceFee {
		fields["fee"] = "Lệ phí phải từ 0 đến 1.000.000.000 đồng"
	}
	maps.Copy(fields, formschema.ValidateDefinition(req.FormFields))
	if len(fields) > 0 {
		return apperr.Validation(fields)
	}
	return nil
}

// lockServiceReferences giữ khóa chia sẻ trên nhóm và phòng ban mà dịch vụ sẽ thuộc về (kiểm cả hai chưa xóa): nhóm /
// phòng ban không bị xóa giữa lúc kiểm và lúc ghi dịch vụ. Khóa trước dòng dịch vụ, cùng thứ tự với xóa phòng ban.
func lockServiceReferences(ctx context.Context, tx *repository.ServiceTypeStore, categoryID, departmentID uint) error {
	fields := map[string]string{}
	if _, err := tx.Categories.LockShared(ctx, categoryID); errors.Is(err, repository.ErrNotFound) {
		fields["category_id"] = "Nhóm dịch vụ không tồn tại hoặc đã bị xóa"
	} else if err != nil {
		return err
	}
	if _, err := tx.Departments.LockShared(ctx, departmentID); errors.Is(err, repository.ErrNotFound) {
		fields["department_id"] = "Phòng ban không tồn tại hoặc đã bị xóa"
	} else if err != nil {
		return err
	}
	if len(fields) > 0 {
		return apperr.Validation(fields)
	}
	return nil
}

// findVisibleService trả dịch vụ viewer được xem; không tồn tại, đã xóa hoặc manager xem dịch vụ phòng khác đều là 404.
func findVisibleService(ctx context.Context, store *repository.ServiceTypeStore, viewer *models.StaffAccount,
	id uint) (*repository.ServiceTypeRow, error) {
	row, err := store.Services.Find(ctx, id)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && !visibleTo(viewer, row.DepartmentID)) {
		return nil, apperr.NotFound(msgServiceNotFound)
	}
	return row, err
}

// lockCurrentDepartment giữ khóa chia sẻ trên phòng ban hiện tại của dịch vụ trước khi khóa dòng dịch vụ (cùng thứ tự
// với xóa phòng ban: phòng → phân công → dịch vụ). Thiếu bước này thì xóa dịch vụ (khóa dịch vụ rồi xóa phân công) và
// xóa phòng ban (xóa phân công rồi tắt dịch vụ) chờ nhau thành deadlock. Phòng đã xóa thì bỏ qua: không còn ai xóa nó.
func lockCurrentDepartment(ctx context.Context, tx *repository.ServiceTypeStore, departmentID uint) error {
	if _, err := tx.Departments.LockShared(ctx, departmentID); err != nil && !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	return nil
}

func lockService(ctx context.Context, tx *repository.ServiceTypeStore, id uint) (*models.ServiceType, error) {
	svc, err := tx.Services.Lock(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.NotFound(msgServiceNotFound)
	}
	return svc, err
}

func rejectTakenServiceCode(ctx context.Context, tx *repository.ServiceTypeStore, code string, exceptID uint) error {
	taken, err := tx.Services.CodeTaken(ctx, code, exceptID)
	if err != nil {
		return err
	}
	if taken {
		return apperr.ConflictFields(msgServiceCodeUsed, map[string]string{"code": msgServiceCodeUsed})
	}
	return nil
}

// serviceConflict: unique index chặn một request khác vừa ghi trùng mã sau lúc kiểm.
func serviceConflict(err error) error {
	if errors.Is(err, repository.ErrDuplicate) {
		return apperr.ConflictFields(msgServiceCodeUsed, map[string]string{"code": msgServiceCodeUsed})
	}
	return err
}
