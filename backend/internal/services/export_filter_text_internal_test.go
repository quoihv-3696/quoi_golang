package services

import (
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// Mô tả bộ lọc ghi vào activity log: mọi bộ lọc đang áp dụng đều có mặt, riêng từ khóa người nộp (có thể là CCCD /
// họ tên) chỉ ghi là có lọc, không ghi nội dung.
func TestApplicationFilterText(t *testing.T) {
	cases := []struct {
		name string
		f    repository.AdminApplicationFilter
		q    AdminApplicationQuery
		want string
	}{
		{"chỉ tab", repository.AdminApplicationFilter{Tab: "holding"}, AdminApplicationQuery{}, "tab=holding"},
		{"đủ bộ lọc", repository.AdminApplicationFilter{Tab: "all", ServiceTypeID: 7, AssigneeID: 3, CitizenQ: "001090000123"},
			AdminApplicationQuery{Status: "approved", ServiceTypeID: 7, AssigneeID: 3, CitizenQ: "001090000123", From: "2026-10-01", To: "2026-10-31"},
			"tab=all, status=approved, service_type_id=7, assignee_id=3, citizen_q=có, from=2026-10-01, to=2026-10-31"},
		{"chỉ assignee", repository.AdminApplicationFilter{Tab: "handled", AssigneeID: 12}, AdminApplicationQuery{AssigneeID: 12},
			"tab=handled, assignee_id=12"},
		{"chỉ khoảng ngày", repository.AdminApplicationFilter{Tab: "all"}, AdminApplicationQuery{From: "2026-01-01", To: "2026-01-02"},
			"tab=all, from=2026-01-01, to=2026-01-02"},
	}
	for _, tc := range cases {
		got := applicationFilterText(tc.f, tc.q)
		if got != tc.want {
			t.Errorf("%s: %q; muốn %q", tc.name, got, tc.want)
		}
		if tc.q.CitizenQ != "" && strings.Contains(got, tc.q.CitizenQ) {
			t.Errorf("%s: log lộ nội dung citizen_q: %q", tc.name, got)
		}
	}
}
