package dto

// ForwardApplicationRequest chuyển hồ sơ cho cán bộ khác (người nhận trở thành người đang giữ). message là tin nhắn nội
// bộ giữa cán bộ (tùy chọn, tối đa 2000 ký tự), công dân không thấy.
type ForwardApplicationRequest struct {
	ToStaffAccountID uint   `json:"to_staff_account_id" example:"12"`
	Message          string `json:"message" example:"Nhờ phòng Địa chính xác minh thửa đất"`
}

// ApplicationNoteRequest là ghi chú của một thao tác, tối đa 2000 ký tự: bắt buộc khi yêu cầu bổ sung (gửi công dân),
// tùy chọn khi duyệt (thành ghi chú kết quả) và khi trả kết quả. Công dân thấy ghi chú này.
type ApplicationNoteRequest struct {
	Note string `json:"note" example:"Vui lòng bổ sung bản sao giấy chứng nhận kết hôn"`
}

// RejectApplicationRequest từ chối hồ sơ; reason bắt buộc, tối đa 2000 ký tự, gửi công dân.
type RejectApplicationRequest struct {
	Reason string `json:"reason" example:"Giấy tờ tùy thân đã hết hạn"`
}

// ForwardRecipient là một cán bộ nhận được hồ sơ chuyển tới: staff / manager đang hoạt động, đã thuộc một phòng ban.
type ForwardRecipient struct {
	ID         uint     `json:"id" example:"12"`
	FullName   string   `json:"full_name" example:"Lê Thị Hoa"`
	Role       string   `json:"role" enums:"staff,manager" example:"staff"`
	Department NamedRef `json:"department"`
}

// ForwardRecipientListResponse là danh sách người nhận (không phân trang), theo tên phòng, manager trước, rồi họ tên.
type ForwardRecipientListResponse struct {
	Data []ForwardRecipient `json:"data"`
}
