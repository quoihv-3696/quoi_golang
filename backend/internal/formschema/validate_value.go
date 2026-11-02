package formschema

import (
	"encoding/json"
	"fmt"
	"math"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/awesome-academy/quoi_golang/backend/internal/phone"
)

// Giới hạn mặc định khi trường không khai báo max_length, và độ dài tối đa của email (cột varchar(255) của tài khoản).
const (
	defaultTextLength     = 255
	defaultTextareaLength = 2000
	maxEmailLength        = 255
	dateLayout            = "2006-01-02"
)

// checkValue kiểm giá trị raw của trường không phải file. Trả giá trị đã chuẩn hóa (nil = chưa nhập) hoặc lý do lỗi.
func checkValue(f Field, raw any) (any, string) {
	if isBlank(f, raw) {
		if f.Required {
			if f.Type == TypeCheckbox {
				return nil, f.Label + " phải được tích"
			}
			return nil, f.Label + " không được để trống"
		}
		if f.Type == TypeCheckbox {
			return false, "" // không gửi = không tích: lưu false như khi gửi false, không để hai cách lưu cùng một ý
		}
		return nil, ""
	}
	switch f.Type {
	case TypeText, TypeTextarea:
		return checkTextValue(f, raw)
	case TypeNumber:
		return checkNumber(f, raw)
	case TypeDate:
		return checkDate(f, raw)
	case TypeSelect:
		return checkSelect(f, raw)
	case TypeCheckbox:
		return checkCheckbox(f, raw)
	case TypeEmail:
		return checkEmail(f, raw)
	case TypePhone:
		return checkPhone(f, raw)
	}
	return nil, f.Label + " có loại không được hỗ trợ"
}

// isBlank: null và chuỗi rỗng (sau khi bỏ khoảng trắng) là chưa nhập. Checkbox false là đã nhập (không tích).
func isBlank(f Field, raw any) bool {
	if raw == nil {
		return true
	}
	s, ok := raw.(string)
	switch {
	case !ok:
		return false
	case f.Type == TypeCheckbox:
		return s == ""
	}
	return strings.TrimSpace(s) == ""
}

func checkTextValue(f Field, raw any) (any, string) {
	s, ok := raw.(string)
	if !ok {
		return nil, f.Label + " phải là chuỗi"
	}
	s = strings.TrimSpace(s)
	limit, multiline := defaultTextLength, false
	if f.Type == TypeTextarea {
		limit, multiline = defaultTextareaLength, true
	}
	if f.MaxLength != nil {
		limit = *f.MaxLength
	}
	switch {
	case !cleanText(s, multiline):
		return nil, f.Label + " chứa ký tự không hợp lệ"
	case utf8.RuneCountInString(s) > limit:
		return nil, fmt.Sprintf("%s tối đa %d ký tự", f.Label, limit)
	}
	return s, ""
}

// cleanText: UTF-8 hợp lệ, không có ký tự điều khiển (kể cả NUL, PostgreSQL không lưu được) và ký tự điều khiển hướng
// chữ (vd. U+202E đảo chiều làm cán bộ đọc sai nội dung); textarea cho xuống dòng / tab.
func cleanText(s string, multiline bool) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		allowedWhitespace := multiline && (r == '\n' || r == '\r' || r == '\t')
		if (unicode.IsControl(r) && !allowedWhitespace) || unicode.Is(unicode.Bidi_Control, r) {
			return false
		}
	}
	return true
}

func checkNumber(f Field, raw any) (any, string) {
	n, ok := raw.(json.Number)
	if !ok {
		return nil, f.Label + " phải là số"
	}
	v, err := strconv.ParseFloat(n.String(), 64)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
		return nil, f.Label + " không phải số hợp lệ"
	}
	switch {
	case f.Min != nil && f.Max != nil && (v < *f.Min || v > *f.Max):
		return nil, fmt.Sprintf("%s phải từ %s đến %s", f.Label, formatFloat(*f.Min), formatFloat(*f.Max))
	case f.Min != nil && v < *f.Min:
		return nil, fmt.Sprintf("%s phải từ %s trở lên", f.Label, formatFloat(*f.Min))
	case f.Max != nil && v > *f.Max:
		return nil, fmt.Sprintf("%s phải từ %s trở xuống", f.Label, formatFloat(*f.Max))
	}
	// Số lưu dạng float64: số nguyên lớn hơn 2^53 không giữ nguyên độ chính xác.
	return v, ""
}

func formatFloat(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func checkDate(f Field, raw any) (any, string) {
	s, ok := raw.(string)
	if !ok {
		return nil, f.Label + " phải là ngày dạng YYYY-MM-DD"
	}
	s = strings.TrimSpace(s)
	if _, err := time.Parse(dateLayout, s); err != nil {
		return nil, f.Label + " phải là ngày hợp lệ dạng YYYY-MM-DD"
	}
	return s, ""
}

func checkSelect(f Field, raw any) (any, string) {
	s, ok := raw.(string)
	if !ok || !slices.Contains(f.Options, strings.TrimSpace(s)) {
		return nil, f.Label + " phải là một trong các lựa chọn của biểu mẫu"
	}
	return strings.TrimSpace(s), ""
}

func checkCheckbox(f Field, raw any) (any, string) {
	b, ok := raw.(bool)
	switch {
	case !ok:
		return nil, f.Label + " phải là true hoặc false"
	case f.Required && !b:
		return nil, f.Label + " phải được tích"
	}
	return b, ""
}

func checkEmail(f Field, raw any) (any, string) {
	s, ok := raw.(string)
	if !ok {
		return nil, f.Label + " không hợp lệ"
	}
	s = strings.TrimSpace(s)
	if addr, err := mail.ParseAddress(s); err != nil || addr.Address != s || len(s) > maxEmailLength || !cleanText(s, false) {
		return nil, f.Label + " không phải email hợp lệ"
	}
	return strings.ToLower(s), ""
}

func checkPhone(f Field, raw any) (any, string) {
	s, ok := raw.(string)
	if !ok {
		return nil, f.Label + " không hợp lệ"
	}
	s = phone.Normalize(strings.TrimSpace(s))
	if !phone.Valid(s) {
		return nil, f.Label + " không phải số điện thoại hợp lệ (bắt đầu bằng 0, hoặc + và mã quốc gia)"
	}
	return s, ""
}
