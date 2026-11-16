package dto

import (
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
)

// PersonRef là một người (cán bộ hoặc công dân) kèm họ tên để hiển thị.
type PersonRef struct {
	ID       uint   `json:"id" example:"7"`
	FullName string `json:"full_name" example:"Trần Văn Nam"`
}

// NamedRef là một đối tượng (vd. dịch vụ) kèm tên để hiển thị.
type NamedRef struct {
	ID   uint   `json:"id" example:"12"`
	Name string `json:"name" example:"Đăng ký khai sinh"`
}

// MyLastAction là thao tác cuối của cán bộ đang xem trên một hồ sơ (tab "Đã xử lý"); recipient chỉ có khi forward.
type MyLastAction struct {
	Action    string     `json:"action" enums:"forward,request_supplement,approve,reject,return_result,upload_response" example:"forward"`
	Recipient *PersonRef `json:"recipient" extensions:"x-nullable"`
	At        time.Time  `json:"at"`
}

// AdminApplicationListItem là một hồ sơ trong danh sách phía cán bộ. received_at chỉ có ở tab holding (lúc tôi nhận
// hồ sơ), my_last_action chỉ có ở tab handled; is_new = tôi đang giữ, chưa mở xem, chưa trả kết quả.
type AdminApplicationListItem struct {
	ID           uint          `json:"id" example:"42"`
	Code         string        `json:"code" example:"HS-20261102-000042"`
	Service      NamedRef      `json:"service"`
	Citizen      PersonRef     `json:"citizen"`
	Department   string        `json:"department" example:"Phòng Tư pháp - Hộ tịch"`
	Status       string        `json:"status" enums:"received,processing,supplement_required,approved,rejected" example:"processing"`
	StatusName   string        `json:"status_name" example:"Đang xử lý"`
	SubmittedAt  time.Time     `json:"submitted_at"`
	ReturnedAt   *time.Time    `json:"returned_at" extensions:"x-nullable"`
	Assignee     *PersonRef    `json:"assignee" extensions:"x-nullable"`
	IsNew        bool          `json:"is_new" example:"true"`
	ReceivedAt   *time.Time    `json:"received_at" extensions:"x-nullable"`
	MyLastAction *MyLastAction `json:"my_last_action" extensions:"x-nullable"`
}

type AdminApplicationListResponse struct {
	Data []AdminApplicationListItem `json:"data"`
	Meta pagination.Meta            `json:"meta"`
}

// AdminApplicationCitizen là người nộp hồ sơ (cán bộ cần để đối chiếu, liên hệ).
type AdminApplicationCitizen struct {
	ID              uint   `json:"id" example:"3"`
	FullName        string `json:"full_name" example:"Nguyễn Văn An"`
	CitizenIDNumber string `json:"citizen_id_number" example:"001090000123"`
	Phone           string `json:"phone" example:"0912345678"`
	Email           string `json:"email" example:"an.nguyen@example.com"`
}

// AdminApplicationEvent là một mốc trên dòng thời gian phía cán bộ (cũ trước): người thao tác (null = công dân),
// người nhận (forward / tự giao lúc nộp) và ghi chú đầy đủ, kể cả tin nhắn chuyển nội bộ.
type AdminApplicationEvent struct {
	Action     string     `json:"action" enums:"submit,forward,request_supplement,supplement,approve,reject,return_result,upload_response" example:"forward"`
	Actor      *PersonRef `json:"actor" extensions:"x-nullable"`
	Recipient  *PersonRef `json:"recipient" extensions:"x-nullable"`
	FromStatus *string    `json:"from_status" extensions:"x-nullable"`
	ToStatus   *string    `json:"to_status" extensions:"x-nullable"`
	Note       *string    `json:"note" extensions:"x-nullable"`
	CreatedAt  time.Time  `json:"created_at"`
}

// AdminApplicationDetailResponse là chi tiết hồ sơ phía cán bộ. allowed_actions là thao tác cán bộ đang xem làm được
// lúc này (rỗng = chỉ xem); form_fields là bản chụp lúc nộp.
type AdminApplicationDetailResponse struct {
	ID              uint                          `json:"id" example:"42"`
	Code            string                        `json:"code" example:"HS-20261102-000042"`
	Status          string                        `json:"status" enums:"received,processing,supplement_required,approved,rejected" example:"processing"`
	StatusName      string                        `json:"status_name" example:"Đang xử lý"`
	Service         MyApplicationService          `json:"service"`
	Citizen         AdminApplicationCitizen       `json:"citizen"`
	Assignee        *PersonRef                    `json:"assignee" extensions:"x-nullable"`
	FormFields      []PublicFormField             `json:"form_fields"`
	FormData        map[string]any                `json:"form_data"`
	Documents       []ApplicationDocumentResponse `json:"documents"`
	Timeline        []AdminApplicationEvent       `json:"timeline"`
	ResultNote      *string                       `json:"result_note" extensions:"x-nullable"`
	RejectionReason *string                       `json:"rejection_reason" extensions:"x-nullable"`
	SubmittedAt     time.Time                     `json:"submitted_at"`
	DecidedAt       *time.Time                    `json:"decided_at" extensions:"x-nullable"`
	ReturnedAt      *time.Time                    `json:"returned_at" extensions:"x-nullable"`
	IsNew           bool                          `json:"is_new" example:"false"`
	AllowedActions  []string                      `json:"allowed_actions" enums:"forward,request_supplement,reject,approve,return_result,upload_response"`
}

// AdminServiceOption là một lựa chọn của bộ lọc dịch vụ trong danh sách hồ sơ; deleted = dịch vụ đã xóa (hồ sơ cũ vẫn
// lọc được).
type AdminServiceOption struct {
	ID      uint   `json:"id" example:"12"`
	Name    string `json:"name" example:"Đăng ký khai sinh"`
	Deleted bool   `json:"deleted" example:"false"`
}

type AdminServiceOptionListResponse struct {
	Data []AdminServiceOption `json:"data"`
}

// ApplicationStatusCountsResponse là số hồ sơ của một tab theo từng trạng thái (thẻ số liệu ở trang tổng quan); trạng
// thái không có hồ sơ là 0.
type ApplicationStatusCountsResponse struct {
	Received           int64 `json:"received" example:"3"`
	Processing         int64 `json:"processing" example:"5"`
	SupplementRequired int64 `json:"supplement_required" example:"1"`
	Approved           int64 `json:"approved" example:"2"`
	Rejected           int64 `json:"rejected" example:"0"`
}

// UnseenCountResponse là số hồ sơ tôi đang giữ mà chưa mở xem (badge "Hồ sơ" trên sidebar).
type UnseenCountResponse struct {
	Count int64 `json:"count" example:"3"`
}
