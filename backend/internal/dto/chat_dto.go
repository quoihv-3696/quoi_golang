package dto

import (
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
)

// ChatPeer là đối phương của thread 1-1.
type ChatPeer struct {
	ID       uint   `json:"id" example:"12"`
	FullName string `json:"full_name" example:"Nguyễn Văn An"`
}

// ChatLastMessage là tin mới nhất của thread trong danh sách.
type ChatLastMessage struct {
	ID        uint      `json:"id" example:"991"`
	SenderID  uint      `json:"sender_id" example:"3"`
	Body      string    `json:"body" example:"Em đã bổ sung giấy tờ"`
	CreatedAt time.Time `json:"created_at"`
}

// ChatThreadResponse là một thread trong danh sách của tôi. peer có với thread 1-1, application_id / application_code
// có với thread hồ sơ; unread_count là số tin chưa đọc của người khác.
type ChatThreadResponse struct {
	ID              uint            `json:"id" example:"7"`
	Kind            string          `json:"kind" enums:"direct,application" example:"direct"`
	Peer            *ChatPeer       `json:"peer" extensions:"x-nullable"`
	ApplicationID   *uint           `json:"application_id" example:"9" extensions:"x-nullable"`
	ApplicationCode *string         `json:"application_code" example:"HS-20261102-000042" extensions:"x-nullable"`
	LastMessage     ChatLastMessage `json:"last_message"`
	UnreadCount     int64           `json:"unread_count" example:"2"`
}

// ChatThreadListResponse là một trang thread, tin mới nhất trước.
type ChatThreadListResponse struct {
	Data []ChatThreadResponse `json:"data"`
	Meta pagination.Meta      `json:"meta"`
}

// ChatThreadRef là thread vừa mở (direct hoặc hồ sơ), chưa kèm tin nhắn.
type ChatThreadRef struct {
	ID              uint      `json:"id" example:"7"`
	Kind            string    `json:"kind" enums:"direct,application" example:"direct"`
	Peer            *ChatPeer `json:"peer" extensions:"x-nullable"`
	ApplicationID   *uint     `json:"application_id" example:"9" extensions:"x-nullable"`
	ApplicationCode *string   `json:"application_code" example:"HS-20261102-000042" extensions:"x-nullable"`
}

// OpenDirectChatRequest mở thread 1-1 với một cán bộ.
type OpenDirectChatRequest struct {
	StaffAccountID uint `json:"staff_account_id" example:"12"`
}

// ChatMessageResponse là một tin nhắn.
type ChatMessageResponse struct {
	ID         uint      `json:"id" example:"991"`
	ThreadID   uint      `json:"thread_id" example:"7"`
	SenderID   uint      `json:"sender_id" example:"3"`
	SenderName string    `json:"sender_name" example:"Trần Thị Bình"`
	Body       string    `json:"body" example:"Em đã bổ sung giấy tờ"`
	CreatedAt  time.Time `json:"created_at"`
}

// ChatMessageListResponse là các tin của thread, mới nhất trước; has_more = còn tin cũ hơn (gọi tiếp với before_id là id
// nhỏ nhất đã nhận).
type ChatMessageListResponse struct {
	Data    []ChatMessageResponse `json:"data"`
	HasMore bool                  `json:"has_more" example:"true"`
}

// SendChatMessageRequest là nội dung tin nhắn (trim; 1–2000 ký tự, tối đa 8000 byte).
type SendChatMessageRequest struct {
	Body string `json:"body" example:"Em đã bổ sung giấy tờ"`
}

// MarkChatReadRequest đặt mốc đã đọc; last_read_message_id bắt buộc, ≥ 1.
type MarkChatReadRequest struct {
	LastReadMessageID *int64 `json:"last_read_message_id" example:"991"`
}

// ChatUnreadResponse là tổng số tin chưa đọc.
type ChatUnreadResponse struct {
	Total int64 `json:"total" example:"4"`
}

// ChatContactResponse là một cán bộ trong danh bạ chat.
type ChatContactResponse struct {
	ID             uint    `json:"id" example:"12"`
	FullName       string  `json:"full_name" example:"Nguyễn Văn An"`
	Email          string  `json:"email" example:"an@dvc.local"`
	Role           string  `json:"role" enums:"staff,manager,super_admin" example:"staff"`
	DepartmentName *string `json:"department_name" example:"Phòng Tư pháp" extensions:"x-nullable"`
}

// ChatContactListResponse là danh bạ (tối đa 20).
type ChatContactListResponse struct {
	Data []ChatContactResponse `json:"data"`
}
