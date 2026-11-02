// Package phone chuẩn hóa và kiểm số điện thoại, dùng chung cho tài khoản công dân / cán bộ và trường phone của form
// nộp hồ sơ.
package phone

import (
	"regexp"
	"strings"
)

// SĐT sau Normalize, 8–15 chữ số: số Việt Nam 0xxx (sau số 0 đầu không còn 0) hoặc số nước ngoài +<mã nước>.
var pattern = regexp.MustCompile(`^(0[1-9][0-9]{6,13}|\+[1-9][0-9]{7,14})$`)

// Normalize đưa các cách viết của một số Việt Nam về một dạng để unique index nhận ra trùng:
// 0912 345 678, +84 912 345 678, +84 0912 345 678 và 0084 912 345 678 đều thành 0912345678;
// số nước ngoài giữ dạng +<mã nước> (00 đổi thành +), không xử lý số 0 đầu vùng của nước khác. Chuỗi chữ số không bắt đầu bằng 0 hay + (vd. 84912345678)
// không biết là số nào nên để nguyên cho Valid từ chối.
func Normalize(s string) string {
	s = strings.NewReplacer(" ", "", ".", "", "-", "").Replace(s)
	if intl, ok := strings.CutPrefix(s, "00"); ok { // 00 là tiền tố gọi quốc tế, như +
		s = "+" + intl
	}
	if local, ok := strings.CutPrefix(s, "+84"); ok {
		s = "0" + strings.TrimPrefix(local, "0")
	}
	return s
}

// Valid cho biết s (đã qua Normalize) là số điện thoại hợp lệ.
func Valid(s string) bool {
	return pattern.MatchString(s)
}
