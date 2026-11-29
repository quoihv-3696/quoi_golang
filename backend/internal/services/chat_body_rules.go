package services

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
)

// Giới hạn nội dung tin nhắn, trùng CHECK chk_chat_messages_body và frontend (NOTE_MAX trong text-length.ts).
const (
	chatBodyMaxRunes = 2000
	chatBodyMaxBytes = 8000
)

// isBidiControl: ký tự định hướng văn bản dùng để giả mạo hiển thị ("Trojan Source"): U+202A–U+202E, U+2066–U+2069,
// U+200E, U+200F, U+061C (Arabic letter mark); cộng U+2028 / U+2029 (ngắt dòng / đoạn Unicode, làm vỡ bố cục một dòng).
// Không cấm U+200D (ZWJ) và U+200C (ZWNJ): emoji ghép (👨‍👩‍👧) và chữ nhiều ngôn ngữ cần chúng.
func isBidiControl(r rune) bool {
	return (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) || r == 0x200E || r == 0x200F ||
		r == 0x061C || r == 0x2028 || r == 0x2029
}

// normalizeChatBody trim (như strings.TrimSpace, frontend đếm y hệt) rồi kiểm nội dung tin nhắn; sai thì 422 ở ô body.
// Cấm ký tự điều khiển trừ xuống dòng \n và tab \t (gồm NUL, \r) và ký tự bidi. Giới hạn cả số ký tự lẫn số byte để chữ
// nhiều byte / emoji không né được giới hạn dung lượng.
func normalizeChatBody(raw string) (string, error) {
	if !utf8.ValidString(raw) {
		return "", apperr.Invalid("body", "Nội dung không phải UTF-8 hợp lệ")
	}
	body := strings.TrimSpace(raw)
	switch {
	case body == "":
		return "", apperr.Invalid("body", "Nội dung tin nhắn không được để trống")
	case utf8.RuneCountInString(body) > chatBodyMaxRunes:
		return "", apperr.Invalid("body", fmt.Sprintf("Tin nhắn tối đa %d ký tự", chatBodyMaxRunes))
	case len(body) > chatBodyMaxBytes:
		return "", apperr.Invalid("body", fmt.Sprintf("Tin nhắn tối đa %d byte", chatBodyMaxBytes))
	}
	for _, r := range body {
		if (unicode.IsControl(r) && r != '\n' && r != '\t') || isBidiControl(r) {
			return "", apperr.Invalid("body", "Tin nhắn chứa ký tự điều khiển không hợp lệ")
		}
	}
	return body, nil
}
