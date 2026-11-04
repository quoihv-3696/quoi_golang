package handlers

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// attachmentDisposition dựng Content-Disposition tải về: filename là bản ASCII dự phòng cho client cũ, filename* là tên
// gốc UTF-8 theo RFC 5987 / 6266.
func attachmentDisposition(name string) string {
	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, asciiFallbackName(name), encodeRFC5987(name))
}

// asciiFallbackName thay ký tự ngoài ASCII in được, dấu nháy kép và "\" bằng "_" (không để client cắt chuỗi hay chèn header).
func asciiFallbackName(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' || r == '%' {
			b.WriteByte('_')
			continue
		}
		b.WriteRune(r)
	}
	if strings.Trim(b.String(), "_. ") == "" {
		return "download"
	}
	return b.String()
}

// encodeRFC5987 mã hóa phần trăm mọi byte ngoài attr-char của RFC 5987 (chữ, số và !#$&+-.^_`|~).
func encodeRFC5987(s string) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "_")
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("!#$&+-.^_`|~", c) >= 0 {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}
