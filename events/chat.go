package events

// ChatMessageCreatedVersion là version payload của TypeChatMessageCreated.
const ChatMessageCreatedVersion = 1

// Kind của thread chat (giá trị cột chat_threads.kind).
const (
	ChatThreadDirect      = "direct"
	ChatThreadApplication = "application"
)

// ChatMessageCreated là payload của event chat.message.created: một tin nhắn nội bộ vừa được lưu. Recipients là các cán
// bộ tham gia thread còn quyền xem (participants ∩ audience lúc gửi, gồm cả người gửi để các tab khác của họ cập nhật).
// ApplicationID chỉ có với thread hồ sơ. Gateway chỉ đẩy thread_id + message_id; nội dung lấy lại qua REST (REST kiểm quyền).
type ChatMessageCreated struct {
	ThreadID      int64       `json:"thread_id"`
	MessageID     int64       `json:"message_id"`
	SenderID      int64       `json:"sender_id"`
	Kind          string      `json:"kind"`
	ApplicationID *int64      `json:"application_id,omitempty"`
	Recipients    []Recipient `json:"recipients"`
}
