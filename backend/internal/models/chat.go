package models

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ChatThread là một cuộc trò chuyện nội bộ. Direct có DirectKey "<id nhỏ>:<id lớn>"; application có ApplicationID.
type ChatThread struct {
	ID            uint `gorm:"primaryKey"`
	Kind          ChatThreadKind
	ApplicationID *uint
	DirectKey     *string
	CreatedAt     time.Time
	// LastMessageAt nil = chưa có tin nhắn nào.
	LastMessageAt *time.Time
}

// ChatDirectKey dựng khóa thread 1-1 không phụ thuộc thứ tự hai người.
func ChatDirectKey(a, b uint) string {
	return fmt.Sprintf("%d:%d", min(a, b), max(a, b))
}

// DirectPeers trả hai cán bộ của thread 1-1; ok=false với thread hồ sơ hoặc khóa hỏng.
func (t ChatThread) DirectPeers() (a, b uint, ok bool) {
	if t.Kind != ChatThreadDirect || t.DirectKey == nil {
		return 0, 0, false
	}
	l, r, found := strings.Cut(*t.DirectKey, ":")
	x, errX := strconv.ParseUint(l, 10, 63)
	y, errY := strconv.ParseUint(r, 10, 63)
	if !found || errX != nil || errY != nil {
		return 0, 0, false
	}
	return uint(x), uint(y), true
}

// ChatParticipant mang trạng thái đọc của một cán bộ trong thread (và là danh sách nhận push, giao với quyền xem).
type ChatParticipant struct {
	ThreadID          uint `gorm:"primaryKey"`
	StaffAccountID    uint `gorm:"primaryKey"`
	LastReadMessageID uint
	JoinedAt          time.Time
}

// ChatMessage là một tin nhắn; không sửa, không xóa.
type ChatMessage struct {
	ID        uint `gorm:"primaryKey"`
	ThreadID  uint
	SenderID  uint
	Body      string
	CreatedAt time.Time `gorm:"autoCreateTime:false;default:now()"`
}
