package events

// RecipientKind phân loại người nhận event (kênh push dùng để chọn phòng WebSocket).
type RecipientKind string

const (
	RecipientCitizen RecipientKind = "citizen"
	RecipientStaff   RecipientKind = "staff"
)

// Recipient là một tài khoản nhận event; ID là id trong bảng tương ứng với Kind.
type Recipient struct {
	Kind RecipientKind `json:"kind"`
	ID   int64         `json:"id"`
}
