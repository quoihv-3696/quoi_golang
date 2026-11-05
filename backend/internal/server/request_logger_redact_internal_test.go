package server

import "testing"

// Ô tìm kiếm có thể là CCCD / họ tên / email: request log chỉ được ghi là có lọc, không ghi nội dung.
func TestRedactURI(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"không có query":            {"/api/admin/export/citizens.csv", "/api/admin/export/citizens.csv"},
		"query không nhạy cảm":      {"/api/admin/applications?tab=all&status=received", "/api/admin/applications?tab=all&status=received"},
		"citizen_q của export":      {"/api/admin/export/applications.csv?tab=all&citizen_q=001090000123", "/api/admin/export/applications.csv?citizen_q=redacted&tab=all"},
		"q của danh sách công dân":  {"/api/admin/citizens?q=Nguy%E1%BB%85n%20An&page=1", "/api/admin/citizens?page=1&q=redacted"},
		"lặp tham số":               {"/x?q=a&q=b", "/x?q=redacted"},
		"query sai mã hóa bỏ query": {"/x?q=%zz001090000123", "/x"},
		"tham số rỗng vẫn che":      {"/x?citizen_q=", "/x?citizen_q=redacted"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := redactURI(tc.in); got != tc.want {
				t.Errorf("redactURI(%q) = %q; muốn %q", tc.in, got, tc.want)
			}
		})
	}
}
