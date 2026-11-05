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

// excelConvertible: chuỗi Excel tự đổi kiểu khi mở CSV mà ExcelText phải giữ nguyên, gồm chữ số ASCII và '-', bắt đầu
// bằng chữ số: CCCD / SĐT (mất số 0 đầu, thành dạng E+11), ngày YYYY-MM-DD hay mã kiểu "01-02" (thành ngày, lưu lại
// theo định dạng ngày của máy nên import không đọc được). Không gồm ký tự " nên bọc ="…" không cần escape.
func excelConvertible(s string) bool {
	if s == "" || s[0] < '0' || s[0] > '9' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if (s[i] < '0' || s[i] > '9') && s[i] != '-' {
			return false
		}
	}
	return true
}

// ExcelText bọc chuỗi excelConvertible thành ="s" để Excel giữ nguyên dạng chữ; chuỗi khác giữ nguyên.
func ExcelText(s string) string {
	if excelConvertible(s) {
		return `="` + s + `"`
	}
	return s
}

// UnwrapExcelText là nghịch đảo của ExcelText: chỉ gỡ ="…" khi nội dung bên trong đúng là thứ ExcelText bọc, nên ô gõ
// tay kiểu ="=HYPERLINK(…)" hay ="" được giữ nguyên như người dùng nhập thay vì bị đổi âm thầm (export sau đó vẫn
// Sanitize nên không thành công thức).
func UnwrapExcelText(s string) string {
	if inner, ok := strings.CutPrefix(s, `="`); ok {
		if inner, ok = strings.CutSuffix(inner, `"`); ok && excelConvertible(inner) {
			return inner
		}
	}
	return s
}
