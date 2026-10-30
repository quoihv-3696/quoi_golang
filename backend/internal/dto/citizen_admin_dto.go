package dto

import (
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
)

// UpdateCitizenRequest là dữ liệu sửa công dân (không có CCCD, mật khẩu, trạng thái khóa). PUT thay toàn bộ.
// updated_at bắt buộc: công dân bị sửa ở nơi khác sau lúc đọc thì 409.
type UpdateCitizenRequest struct {
	FullName         string     `json:"full_name" example:"Nguyễn Văn An"`
	DateOfBirth      string     `json:"date_of_birth" example:"1990-05-20"`
	Gender           string     `json:"gender" enums:"male,female,other" example:"male"`
	PermanentAddress string     `json:"permanent_address" example:"12 Lý Thường Kiệt, Hoàn Kiếm, Hà Nội"`
	Address          *string    `json:"address" example:"45 Nguyễn Trãi, Thanh Xuân, Hà Nội" extensions:"x-nullable"`
	Phone            string     `json:"phone" example:"0912345678"`
	Email            string     `json:"email" example:"an.nguyen@example.com"`
	UpdatedAt        *time.Time `json:"updated_at" example:"2026-10-29T09:30:00.123456+07:00"`
}

// AdminCitizenResponse là công dân trong trang quản trị: như CitizenResponse kèm updated_at (khóa lạc quan khi sửa).
type AdminCitizenResponse struct {
	CitizenResponse
	UpdatedAt time.Time `json:"updated_at"`
}

// AdminCitizenDetailResponse kèm số hồ sơ đã nộp và số hồ sơ chưa trả kết quả.
type AdminCitizenDetailResponse struct {
	AdminCitizenResponse
	ApplicationCount int64 `json:"application_count" example:"4"`
	OpenApplications int64 `json:"open_applications" example:"1"`
}

func NewAdminCitizenResponse(c *models.Citizen) AdminCitizenResponse {
	return AdminCitizenResponse{CitizenResponse: NewCitizenResponse(c), UpdatedAt: c.UpdatedAt}
}

type AdminCitizenListResponse struct {
	Data []AdminCitizenResponse `json:"data"`
	Meta pagination.Meta        `json:"meta"`
}

// CitizenListQuery là bộ lọc danh sách công dân (query string), đã đọc nguyên văn: service kiểm giá trị.
type CitizenListQuery struct {
	Status string
	Q      string
}
