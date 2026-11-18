package services_test

import (
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// Chỉ cache trang 1..10 với size mặc định (20) hoặc tối đa (100); tổ hợp khác đọc DB để số key có trần.
func TestCatalogListKey_Allowlist(t *testing.T) {
	cases := []struct {
		category   uint
		page, size int
		want       string
	}{
		{0, 1, pagination.DefaultSize, "services:c0:p1:s20"},
		{3, 10, pagination.MaxSize, "services:c3:p10:s100"},
		{0, 11, pagination.DefaultSize, ""},
		{0, pagination.MaxPage, pagination.MaxSize, ""},
		{0, 1, 37, ""},
		{0, 1, 1, ""},
	}
	for _, tc := range cases {
		key, ok := services.CatalogListKey(tc.category, pagination.Page{Page: tc.page, Size: tc.size})
		if key != tc.want || ok != (tc.want != "") {
			t.Errorf("category %d page %d size %d: (%q, %v); muốn %q", tc.category, tc.page, tc.size, key, ok, tc.want)
		}
	}
}
