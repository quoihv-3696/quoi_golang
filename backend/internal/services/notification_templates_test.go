package services

import (
	"strings"
	"testing"
	"time"
)

// Cả 4 loại thông báo: tiêu đề và nội dung đều có mã hồ sơ và tên dịch vụ, ghi chú / lý do (nếu có) hiện đúng nguyên văn.
func TestNotificationTemplates_RenderAllFourTypes(t *testing.T) {
	const service, code = "Đăng ký khai sinh", "HS-20261102-000042"
	at := time.Date(2026, 11, 2, 2, 30, 0, 0, time.UTC)
	tests := []struct {
		name    string
		render  func() (string, string)
		inTitle string
		inBody  []string
	}{
		{"received", func() (string, string) { return receivedNotice(service, code, at) }, "đã được tiếp nhận", []string{"02/11/2026 09:30"}},
		{"supplement_required", func() (string, string) { return supplementRequiredNotice(service, code, "Thiếu bản sao CCCD") }, "cần bổ sung", []string{"Thiếu bản sao CCCD"}},
		{"approved", func() (string, string) { return approvedNotice(service, code, "Nhận kết quả tại quầy 3") }, "đã được duyệt", []string{"Nhận kết quả tại quầy 3"}},
		{"rejected", func() (string, string) { return rejectedNotice(service, code, "Hồ sơ không hợp lệ") }, "bị từ chối", []string{"Hồ sơ không hợp lệ"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			title, body := tc.render()
			if strings.TrimSpace(title) == "" || strings.TrimSpace(body) == "" {
				t.Fatalf("tiêu đề %q hoặc nội dung %q rỗng", title, body)
			}
			if !strings.Contains(title, code) || !strings.Contains(title, tc.inTitle) {
				t.Errorf("tiêu đề %q thiếu mã hồ sơ hoặc %q", title, tc.inTitle)
			}
			for _, want := range append([]string{code, service}, tc.inBody...) {
				if !strings.Contains(body, want) {
					t.Errorf("nội dung %q thiếu %q", body, want)
				}
			}
		})
	}
}

// Ghi chú rỗng (vd. duyệt không kèm ghi chú) bỏ hẳn câu ghi chú, không để lại "Ghi chú kết quả: ."; ghi chú đã có dấu
// kết câu không bị thêm dấu chấm thứ hai.
func TestNotificationTemplates_EmptyNoteLeavesNoDanglingLabel(t *testing.T) {
	const service, code = "Đăng ký khai sinh", "HS-20261102-000042"
	for name, body := range map[string]string{
		"supplement": func() string { _, b := supplementRequiredNotice(service, code, "  "); return b }(),
		"approved":   func() string { _, b := approvedNotice(service, code, ""); return b }(),
		"rejected":   func() string { _, b := rejectedNotice(service, code, ""); return b }(),
	} {
		if strings.Contains(body, ": .") || strings.Contains(body, "Ghi chú") || strings.Contains(body, "Lý do") || strings.Contains(body, "  ") {
			t.Errorf("%s: %q còn nhãn ghi chú rỗng hoặc khoảng trắng thừa", name, body)
		}
	}
	if _, body := rejectedNotice(service, code, "Thiếu giấy tờ."); strings.Contains(body, "giấy tờ..") {
		t.Errorf("lặp dấu chấm: %q", body)
	}
}
