package auth

import (
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

const (
	MinPasswordLength = 8
	// MaxPasswordBytes: bcrypt chỉ dùng 72 byte đầu, dài hơn thì phần sau bị bỏ qua âm thầm nên chặn luôn.
	MaxPasswordBytes = 72
)

// ValidatePassword trả lý do mật khẩu không hợp lệ, hoặc "" nếu dùng được.
func ValidatePassword(plain string) string {
	switch {
	case len([]rune(plain)) < MinPasswordLength:
		return fmt.Sprintf("Mật khẩu tối thiểu %d ký tự", MinPasswordLength)
	case len(plain) > MaxPasswordBytes:
		return fmt.Sprintf("Mật khẩu tối đa %d byte", MaxPasswordBytes)
	}
	return ""
}

func HashPassword(plain string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func CheckPassword(hash, plain string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

// dummyHash tạo sẵn khi khởi động: tạo lúc cần thì lần sai CCCD đầu tiên chậm gấp đôi, lộ đúng điều cần giấu.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("tai-khoan-khong-ton-tai"), bcrypt.DefaultCost)

// SpendPasswordCheck tốn thời gian như một lần so mật khẩu thật. Gọi khi không tìm thấy tài khoản để thời gian
// phản hồi không cho biết số CCCD / email nào đã có tài khoản.
func SpendPasswordCheck(plain string) {
	_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(plain))
}
