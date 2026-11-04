package dto

import (
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
)

// MyApplicationListResponse là một trang hồ sơ của công dân, mới nộp trước; mỗi dòng như hồ sơ gần đây ở trang hồ sơ.
type MyApplicationListResponse struct {
	Data []RecentApplicationResponse `json:"data"`
	Meta pagination.Meta             `json:"meta"`
}

// MyApplicationService là dịch vụ của hồ sơ và cơ quan tiếp nhận (lấy cả khi dịch vụ / phòng ban đã xóa mềm).
type MyApplicationService struct {
	ID         uint             `json:"id" example:"12"`
	Code       string           `json:"code" example:"TP-KHAISINH"`
	Name       string           `json:"name" example:"Đăng ký khai sinh"`
	Department PublicDepartment `json:"department"`
}

// ApplicationDocumentResponse là một tài liệu của hồ sơ: submission (lúc nộp, field_key là trường file của form),
// supplement (công dân bổ sung), response (cơ quan gửi). Tải tệp qua /me/applications/{code}/documents/{id}.
type ApplicationDocumentResponse struct {
	ID        uint      `json:"id" example:"31"`
	Kind      string    `json:"kind" enums:"submission,supplement,response" example:"submission"`
	FieldKey  *string   `json:"field_key" example:"ct01_form" extensions:"x-nullable"`
	FileName  string    `json:"file_name" example:"to-khai-ct01.pdf"`
	MimeType  string    `json:"mime_type" example:"application/pdf"`
	SizeBytes int64     `json:"size_bytes" example:"183245"`
	CreatedAt time.Time `json:"created_at"`
}

// ApplicationEventResponse là một mốc trên dòng thời gian của công dân (cũ trước). Không có tên / id cán bộ; ghi chú
// chỉ có ở mốc gửi công dân (yêu cầu bổ sung, từ chối, kết quả, bổ sung của chính công dân), chuyển xử lý nội bộ thì
// note luôn null.
type ApplicationEventResponse struct {
	Action     string    `json:"action" enums:"submit,forward,request_supplement,supplement,approve,reject,return_result,upload_response" example:"submit"`
	FromStatus *string   `json:"from_status" example:"supplement_required" extensions:"x-nullable"`
	ToStatus   *string   `json:"to_status" example:"processing" extensions:"x-nullable"`
	Note       *string   `json:"note" extensions:"x-nullable"`
	CreatedAt  time.Time `json:"created_at"`
}

// MyApplicationDetailResponse là chi tiết hồ sơ của công dân. form_fields là bản chụp các trường lúc nộp (đọc nhãn
// cho form_data dù dịch vụ đã sửa form); allowed_actions là thao tác công dân làm được lúc này (chỉ có "supplement").
type MyApplicationDetailResponse struct {
	ID              uint                          `json:"id" example:"42"`
	Code            string                        `json:"code" example:"HS-20261102-000042"`
	Status          string                        `json:"status" enums:"received,processing,supplement_required,approved,rejected" example:"supplement_required"`
	StatusName      string                        `json:"status_name" example:"Yêu cầu bổ sung"`
	Service         MyApplicationService          `json:"service"`
	FormFields      []PublicFormField             `json:"form_fields"`
	FormData        map[string]any                `json:"form_data"`
	Documents       []ApplicationDocumentResponse `json:"documents"`
	Timeline        []ApplicationEventResponse    `json:"timeline"`
	ResultNote      *string                       `json:"result_note" extensions:"x-nullable"`
	RejectionReason *string                       `json:"rejection_reason" extensions:"x-nullable"`
	SubmittedAt     time.Time                     `json:"submitted_at"`
	DecidedAt       *time.Time                    `json:"decided_at" extensions:"x-nullable"`
	ReturnedAt      *time.Time                    `json:"returned_at" extensions:"x-nullable"`
	AllowedActions  []string                      `json:"allowed_actions" enums:"supplement"`
}
