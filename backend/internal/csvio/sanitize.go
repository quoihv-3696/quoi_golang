// Package csvio đọc / ghi CSV cho import / export: chống CSV injection và giữ số 0 đầu khi mở bằng Excel.
package csvio

import "strings"

// formulaPrefixes là ký tự đầu khiến Excel / Sheets coi ô là công thức.
const formulaPrefixes = "=+-@\t\r"

// needsEscape: ô bắt đầu bằng ký tự công thức, hoặc bằng các dấu ' rồi mới tới ký tự công thức. Trường hợp sau cũng
// phải thêm ' để Unsanitize(Sanitize(x)) == x với mọi x (nếu không, "'=x" sẽ bị gỡ nhầm thành "=x").
func needsEscape(s string) bool {
	s = strings.TrimLeft(s, "'")
	return s != "" && strings.IndexByte(formulaPrefixes, s[0]) >= 0
}

// Sanitize thêm dấu ' vào đầu ô bắt đầu bằng = + - @ tab CR để Excel không chạy ô như công thức.
func Sanitize(s string) string {
	if needsEscape(s) {
		return "'" + s
	}
	return s
}

// Unsanitize là nghịch đảo chính xác của Sanitize: chỉ gỡ một ' đầu khi phần còn lại vẫn cần escape, nên "'abc" giữ nguyên.
func Unsanitize(s string) string {
	if s != "" && s[0] == '\'' && needsEscape(s[1:]) {
		return s[1:]
	}
	return s
}

// ExcelText bọc chuỗi toàn chữ số ASCII thành ="s" để Excel giữ nguyên (không mất số 0 đầu, không đổi sang dạng khoa học).
func ExcelText(s string) string {
	if s == "" {
		return s
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return s
		}
	}
	return `="` + s + `"`
}

// UnwrapExcelText gỡ dạng ="…" về nội dung bên trong; chuỗi khác giữ nguyên.
func UnwrapExcelText(s string) string {
	if len(s) >= 3 && strings.HasPrefix(s, `="`) && strings.HasSuffix(s, `"`) {
		return s[2 : len(s)-1]
	}
	return s
}
