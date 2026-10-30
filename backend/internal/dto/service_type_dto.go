package dto

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/formschema"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// ServiceTypeRequest là dữ liệu tạo / sửa dịch vụ. PUT thay toàn bộ, kể cả form_fields.
type ServiceTypeRequest struct {
	Code               string             `json:"code" example:"CT-TT"`
	Name               string             `json:"name" example:"Đăng ký thường trú"`
	Description        *string            `json:"description" example:"Đăng ký thường trú tại nơi ở hợp pháp" extensions:"x-nullable"`
	Requirements       *string            `json:"requirements" example:"Xuất trình bản gốc giấy tờ khi nhận kết quả" extensions:"x-nullable"`
	CategoryID         uint               `json:"category_id" example:"1"`
	DepartmentID       uint               `json:"department_id" example:"1"`
	ProcessingTimeDays int                `json:"processing_time_days" example:"7"`
	Fee                int64              `json:"fee" example:"20000"`
	FormFields         []formschema.Field `json:"form_fields"`
	IsActive           bool               `json:"is_active" example:"true"`
}

// UpdateServiceTypeRequest kèm updated_at đã đọc (khóa lạc quan): dịch vụ đã bị sửa ở nơi khác sau lúc đọc thì 409,
// tránh ghi đè form người khác vừa đổi.
type UpdateServiceTypeRequest struct {
	ServiceTypeRequest
	UpdatedAt *time.Time `json:"updated_at" example:"2026-10-29T09:30:00.123456+07:00"`
}

// CategoryRef là nhóm dịch vụ được nhắc tới trong dịch vụ.
type CategoryRef struct {
	ID   uint   `json:"id" example:"1"`
	Name string `json:"name" example:"Đăng ký và quản lý cư trú"`
}

// ServiceTypeSummary là một dòng của danh sách dịch vụ.
type ServiceTypeSummary struct {
	ID                 uint          `json:"id" example:"1"`
	Code               string        `json:"code" example:"CT-TT"`
	Name               string        `json:"name" example:"Đăng ký thường trú"`
	Category           CategoryRef   `json:"category"`
	Department         DepartmentRef `json:"department"`
	ProcessingTimeDays int           `json:"processing_time_days" example:"7"`
	Fee                int64         `json:"fee" example:"20000"`
	IsActive           bool          `json:"is_active" example:"true"`
	AssigneeCount      int64         `json:"assignee_count" example:"2"`
	UpdatedAt          time.Time     `json:"updated_at"`
}

// ServiceTypeResponse là chi tiết dịch vụ kèm định nghĩa form.
type ServiceTypeResponse struct {
	ServiceTypeSummary
	Description  *string            `json:"description" extensions:"x-nullable"`
	Requirements *string            `json:"requirements" extensions:"x-nullable"`
	FormFields   []formschema.Field `json:"form_fields"`
}

func NewServiceTypeSummary(row repository.ServiceTypeRow) ServiceTypeSummary {
	return ServiceTypeSummary{ID: row.ID, Code: row.Code, Name: row.Name,
		Category:           CategoryRef{ID: row.CategoryID, Name: row.CategoryName},
		Department:         DepartmentRef{ID: row.DepartmentID, Name: row.DepartmentName},
		ProcessingTimeDays: row.ProcessingTimeDays, Fee: row.Fee, IsActive: row.IsActive,
		AssigneeCount: row.AssigneeCount, UpdatedAt: row.UpdatedAt}
}

func NewServiceTypeResponse(row repository.ServiceTypeRow) (ServiceTypeResponse, error) {
	fields := []formschema.Field{}
	if len(row.FormFields) > 0 {
		if err := json.Unmarshal(row.FormFields, &fields); err != nil {
			return ServiceTypeResponse{}, fmt.Errorf("đọc form_fields của dịch vụ %d: %w", row.ID, err)
		}
	}
	return ServiceTypeResponse{ServiceTypeSummary: NewServiceTypeSummary(row), Description: row.Description,
		Requirements: row.Requirements, FormFields: fields}, nil
}

// ServiceTypeListResponse cùng dạng pagination.List[ServiceTypeSummary] (swag không đọc được generic khác package).
type ServiceTypeListResponse struct {
	Data []ServiceTypeSummary `json:"data"`
	Meta pagination.Meta      `json:"meta"`
}

// AddServiceAssigneeRequest gán một cán bộ cùng phòng ban phụ trách dịch vụ.
type AddServiceAssigneeRequest struct {
	StaffAccountID uint `json:"staff_account_id" example:"5"`
}

// ServiceAssigneeResponse là cán bộ phụ trách dịch vụ.
type ServiceAssigneeResponse struct {
	ID       uint   `json:"id" example:"5"`
	FullName string `json:"full_name" example:"Trần Văn Nam"`
	Email    string `json:"email" example:"staff.tuphap1@dvc.local"`
	Role     string `json:"role" enums:"staff,manager" example:"staff"`
	Status   string `json:"status" enums:"active,locked" example:"active"`
}

func NewServiceAssigneeResponse(row repository.AssigneeRow) ServiceAssigneeResponse {
	return ServiceAssigneeResponse{ID: row.ID, FullName: row.FullName, Email: row.Email, Role: string(row.Role),
		Status: string(row.Status)}
}

type ServiceAssigneeListResponse struct {
	Data []ServiceAssigneeResponse `json:"data"`
}
