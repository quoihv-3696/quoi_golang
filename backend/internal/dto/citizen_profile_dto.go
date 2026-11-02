package dto

import (
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// UpdateProfileRequest là dữ liệu công dân tự sửa hồ sơ: như admin sửa công dân (PUT thay toàn bộ, bắt buộc
// updated_at). citizen_id_number không bắt buộc, chỉ để báo lỗi rõ khi client cố đổi CCCD (khác số đang lưu → 422;
// rỗng / null thì bỏ qua).
type UpdateProfileRequest struct {
	UpdateCitizenRequest
	CitizenIDNumber *string `json:"citizen_id_number,omitempty" example:"001090000123"`
}

// RecentApplicationResponse là một hồ sơ trong danh sách hồ sơ gần đây của trang hồ sơ công dân.
type RecentApplicationResponse struct {
	ID          uint       `json:"id" example:"12"`
	Code        string     `json:"code" example:"HS-20261101-000012"`
	ServiceName string     `json:"service_name" example:"Cấp bản sao trích lục khai sinh"`
	Status      string     `json:"status" enums:"received,processing,supplement_required,approved,rejected" example:"processing"`
	StatusName  string     `json:"status_name" example:"Đang xử lý"`
	SubmittedAt time.Time  `json:"submitted_at"`
	ReturnedAt  *time.Time `json:"returned_at"`
}

// ProfileResponse là hồ sơ công dân đang đăng nhập: thông tin cá nhân, updated_at (gửi lại khi sửa), tổng số hồ sơ đã
// nộp và tối đa 5 hồ sơ mới nhất (danh sách đầy đủ ở /me/applications).
type ProfileResponse struct {
	CitizenResponse
	UpdatedAt          time.Time                   `json:"updated_at"`
	ApplicationsCount  int64                       `json:"applications_count" example:"3"`
	RecentApplications []RecentApplicationResponse `json:"recent_applications"`
}

func NewProfileResponse(c *models.Citizen, count int64, recent []repository.ApplicationRow) ProfileResponse {
	apps := make([]RecentApplicationResponse, len(recent))
	for i, a := range recent {
		apps[i] = RecentApplicationResponse{ID: a.ID, Code: a.Code, ServiceName: a.ServiceName, Status: string(a.Status),
			StatusName: a.StatusName, SubmittedAt: a.SubmittedAt, ReturnedAt: a.ReturnedAt}
	}
	return ProfileResponse{CitizenResponse: NewCitizenResponse(c), UpdatedAt: c.UpdatedAt, ApplicationsCount: count,
		RecentApplications: apps}
}
