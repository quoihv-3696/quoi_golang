package dto

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/formschema"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// DTO công khai của danh mục dịch vụ: chỉ thông tin công dân cần, không lộ cột nội bộ (trạng thái bật, phân công...).

// PublicCategoryResponse là nhóm dịch vụ trên trang công dân.
type PublicCategoryResponse struct {
	ID          uint    `json:"id" example:"3"`
	Name        string  `json:"name" example:"Tư pháp - Hộ tịch"`
	Description *string `json:"description" example:"Lý lịch tư pháp, đăng ký khai sinh, đăng ký khai tử." extensions:"x-nullable"`
}

type PublicCategoryListResponse struct {
	Data []PublicCategoryResponse `json:"data"`
}

func NewPublicCategoryResponse(c models.ServiceCategory) PublicCategoryResponse {
	return PublicCategoryResponse{ID: c.ID, Name: c.Name, Description: c.Description}
}

// PublicDepartment là cơ quan tiếp nhận hồ sơ.
type PublicDepartment struct {
	Name    string  `json:"name" example:"Phòng Tư pháp - Hộ tịch"`
	Address *string `json:"address" example:"Tầng 1, UBND quận, 12 Lê Lợi" extensions:"x-nullable"`
}

// PublicServiceSummary là một dịch vụ trong danh sách; fee = 0 là miễn phí.
type PublicServiceSummary struct {
	ID                 uint             `json:"id" example:"12"`
	Code               string           `json:"code" example:"TP-KHAISINH"`
	Name               string           `json:"name" example:"Đăng ký khai sinh"`
	Category           CategoryRef      `json:"category"`
	Department         PublicDepartment `json:"department"`
	ProcessingTimeDays int              `json:"processing_time_days" example:"1"`
	Fee                int64            `json:"fee" example:"0"`
}

// PublicFormField là một trường trên form nộp hồ sơ, như formschema.Field nhưng bỏ cờ active nội bộ (API chỉ trả
// trường đang bật). Liệt kê tường minh: thuộc tính mới của formschema.Field chỉ ra API công khai khi thêm vào đây.
type PublicFormField struct {
	Key       string   `json:"key" example:"child_name"`
	Label     string   `json:"label" example:"Họ tên trẻ"`
	Type      string   `json:"type" enums:"text,textarea,number,date,select,checkbox,email,phone,file" example:"text"`
	Required  bool     `json:"required" example:"true"`
	Help      *string  `json:"help,omitempty" example:"Ghi đúng như trên giấy chứng sinh"`
	Options   []string `json:"options,omitempty"`
	MaxLength *int     `json:"max_length,omitempty" example:"255"`
	Min       *float64 `json:"min,omitempty"`
	Max       *float64 `json:"max,omitempty"`
	Multiple  bool     `json:"multiple,omitempty" example:"false"`
}

func newPublicFormField(f formschema.Field) PublicFormField {
	return PublicFormField{Key: f.Key, Label: f.Label, Type: f.Type, Required: f.Required, Help: f.Help,
		Options: f.Options, MaxLength: f.MaxLength, Min: f.Min, Max: f.Max, Multiple: f.Multiple}
}

// PublicServiceDetail là chi tiết dịch vụ: form_fields chỉ gồm trường đang bật; giấy tờ cần nộp là các trường type
// file, requirements là ghi chú tự do. updated_at là phiên bản form: gửi lại làm service_version khi nộp hồ sơ để biết
// dịch vụ có bị sửa trong lúc công dân điền hay không.
type PublicServiceDetail struct {
	PublicServiceSummary
	Description  *string           `json:"description" extensions:"x-nullable"`
	Requirements *string           `json:"requirements" extensions:"x-nullable"`
	FormFields   []PublicFormField `json:"form_fields"`
	UpdatedAt    time.Time         `json:"updated_at" example:"2026-11-02T09:30:00.123456+07:00"`
}

type PublicServiceListResponse struct {
	Data []PublicServiceSummary `json:"data"`
	Meta pagination.Meta        `json:"meta"`
}

func NewPublicServiceSummary(row repository.ServiceTypeRow) PublicServiceSummary {
	return PublicServiceSummary{ID: row.ID, Code: row.Code, Name: row.Name,
		Category:           CategoryRef{ID: row.CategoryID, Name: row.CategoryName},
		Department:         PublicDepartment{Name: row.DepartmentName, Address: row.DepartmentAddress},
		ProcessingTimeDays: row.ProcessingTimeDays, Fee: row.Fee}
}

func NewPublicServiceDetail(row repository.ServiceTypeRow) (PublicServiceDetail, error) {
	var fields []formschema.Field
	if len(row.FormFields) > 0 {
		if err := json.Unmarshal(row.FormFields, &fields); err != nil {
			return PublicServiceDetail{}, fmt.Errorf("đọc form_fields của dịch vụ %d: %w", row.ID, err)
		}
	}
	active := []PublicFormField{}
	for _, f := range fields {
		if f.IsActive() {
			active = append(active, newPublicFormField(f))
		}
	}
	return PublicServiceDetail{PublicServiceSummary: NewPublicServiceSummary(row), Description: row.Description,
		Requirements: row.Requirements, FormFields: active, UpdatedAt: row.UpdatedAt}, nil
}
