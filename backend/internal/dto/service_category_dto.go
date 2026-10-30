package dto

import (
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// ServiceCategoryRequest là dữ liệu tạo / sửa nhóm dịch vụ. sort_order nhỏ hiển thị trước.
type ServiceCategoryRequest struct {
	Code        string  `json:"code" example:"CT"`
	Name        string  `json:"name" example:"Đăng ký và quản lý cư trú"`
	Description *string `json:"description" example:"Thường trú, tạm trú, lưu trú, tạm vắng" extensions:"x-nullable"`
	SortOrder   int     `json:"sort_order" example:"1"`
}

// UpdateServiceCategoryRequest kèm updated_at đã đọc (khóa lạc quan): nhóm đã bị sửa ở nơi khác sau lúc đọc thì 409.
type UpdateServiceCategoryRequest struct {
	ServiceCategoryRequest
	UpdatedAt *time.Time `json:"updated_at" example:"2026-10-29T09:30:00.123456+07:00"`
}

// ServiceCategoryResponse là nhóm dịch vụ kèm số dịch vụ (chưa xóa, kể cả đang tắt).
type ServiceCategoryResponse struct {
	ID           uint      `json:"id" example:"1"`
	Code         string    `json:"code" example:"CT"`
	Name         string    `json:"name" example:"Đăng ký và quản lý cư trú"`
	Description  *string   `json:"description" example:"Thường trú, tạm trú, lưu trú, tạm vắng" extensions:"x-nullable"`
	SortOrder    int       `json:"sort_order" example:"1"`
	ServiceCount int64     `json:"service_count" example:"6"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func NewServiceCategoryResponse(row repository.CategoryRow) ServiceCategoryResponse {
	return ServiceCategoryResponse{ID: row.ID, Code: row.Code, Name: row.Name, Description: row.Description,
		SortOrder: row.SortOrder, ServiceCount: row.ServiceCount, UpdatedAt: row.UpdatedAt}
}

type ServiceCategoryListResponse struct {
	Data []ServiceCategoryResponse `json:"data"`
}
