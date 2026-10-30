package server_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/formschema"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

type catalogFixture struct {
	active, inactive, deleted, power *models.ServiceType
	justice, energy, empty           *models.ServiceCategory
}

// newCatalogFixture: nhóm "Tư pháp" (thứ tự 1) có 1 dịch vụ bật + 1 tắt, nhóm "Điện" (thứ tự 2) có 1 dịch vụ bật + 1
// đã xóa, nhóm "Rỗng" chỉ có dịch vụ tắt. Thứ tự nhóm khác thứ tự theo tên, thứ tự dịch vụ theo tên khác theo mã, để
// test bắt được xếp sai cột.
func newCatalogFixture(t *testing.T, db *gorm.DB) catalogFixture {
	t.Helper()
	department := testutil.Department(t, db, "TPHT")
	db.Model(department).Update("address", "Tầng 1, 12 Lê Lợi")
	category := func(code, name string, order int) *models.ServiceCategory {
		c := &models.ServiceCategory{Code: code, Name: name, SortOrder: order}
		if err := db.Create(c).Error; err != nil {
			t.Fatal(err)
		}
		return c
	}
	service := func(code, name string, c *models.ServiceCategory, active bool) *models.ServiceType {
		on, off := true, false
		s := &models.ServiceType{Code: code, Name: name, CategoryID: c.ID, DepartmentID: department.ID, ProcessingTimeDays: 1,
			IsActive: active, FormFields: models.MustJSON([]formschema.Field{
				{Key: "child_name", Label: "Họ tên trẻ", Type: formschema.TypeText, Required: true, Active: &on},
				{Key: "birth_weight", Label: "Cân nặng", Type: formschema.TypeNumber, Active: &off},
				{Key: "birth_notice", Label: "Giấy chứng sinh", Type: formschema.TypeFile, Required: true, Active: &on},
			})}
		if err := db.Create(s).Error; err != nil {
			t.Fatal(err)
		}
		return s
	}
	f := catalogFixture{justice: category("TP", "Tư pháp", 1), energy: category("EVN", "Điện", 2), empty: category("X", "Rỗng", 0)}
	f.active = service("TP-KHAISINH", "Đăng ký khai sinh", f.justice, true)
	f.inactive = service("TP-KETHON", "Đăng ký kết hôn", f.justice, false)
	f.power = service("Z-CAPMOI", "Cấp điện mới", f.energy, true)
	f.deleted = service("EVN-CU", "Dịch vụ điện cũ", f.energy, true)
	db.Delete(f.deleted)
	service("X-1", "Dịch vụ tạm dừng", f.empty, false)
	return f
}

func TestServiceCatalogAPI_CategoriesAndList(t *testing.T) {
	s := newAuthServer(t, nil)
	f := newCatalogFixture(t, s.db)
	get := func(path string) testutil.Response { return testutil.Do(t, s.e, http.MethodGet, path) }

	categories := get("/api/service-categories")
	data, _ := categories.JSON["data"].([]any)
	if categories.Status != http.StatusOK || len(data) != 2 || data[0].(map[string]any)["name"] != "Tư pháp" ||
		data[1].(map[string]any)["name"] != "Điện" {
		t.Errorf("nhóm công khai: %d %s; muốn Tư pháp, Điện (theo sort_order, bỏ nhóm không có dịch vụ đang nhận)",
			categories.Status, categories.Body)
	}

	names := func(res testutil.Response) string {
		var out []string
		rows, _ := res.JSON["data"].([]any)
		for _, r := range rows {
			out = append(out, r.(map[string]any)["name"].(string))
		}
		return strings.Join(out, ",")
	}
	cases := []struct{ name, query, want string }{
		{"chỉ dịch vụ đang nhận, theo tên (không theo mã)", "", "Cấp điện mới,Đăng ký khai sinh"},
		{"tìm không dấu", "?q=dang%20ky", "Đăng ký khai sinh"},
		{"tìm đ không dấu", "?q=dien", "Cấp điện mới"},
		{"tìm theo mã, khác hoa thường", "?q=khaisinh", "Đăng ký khai sinh"},
		{"% là ký tự thường", "?q=%25", ""},
		{"_ là ký tự thường", "?q=TP_", ""},
		{"chữ hoa có dấu", "?q=%C4%90%C4%82NG%20K%C3%9D", "Đăng ký khai sinh"},
		{"lọc nhóm", fmt.Sprintf("?category_id=%d", f.energy.ID), "Cấp điện mới"},
		{"nhóm không có dịch vụ đang nhận", fmt.Sprintf("?category_id=%d", f.empty.ID), ""},
		{"phân trang", "?page=2&size=1", "Đăng ký khai sinh"},
	}
	for _, tc := range cases {
		res := get("/api/services" + tc.query)
		if res.Status != http.StatusOK || names(res) != tc.want {
			t.Errorf("%s: %d %q; muốn %q", tc.name, res.Status, names(res), tc.want)
		}
	}
	page := get("/api/services?page=2&size=1")
	if meta, _ := page.JSON["meta"].(map[string]any); meta["total"] != float64(2) || meta["page"] != float64(2) {
		t.Errorf("meta = %v; muốn total 2, page 2", page.JSON["meta"])
	}
	row := get("/api/services?q=khaisinh").JSON["data"].([]any)[0].(map[string]any)
	department, _ := row["department"].(map[string]any)
	if department["name"] != "Phòng TPHT" || department["address"] != "Tầng 1, 12 Lê Lợi" || row["fee"] != float64(0) {
		t.Errorf("dòng dịch vụ = %v", row)
	}
	for _, internal := range []string{"is_active", "assignee_count", "updated_at", "form_fields"} {
		if _, ok := row[internal]; ok {
			t.Errorf("danh sách công khai lộ trường %s", internal)
		}
	}
	for bad, field := range map[string]string{"?category_id=abc": "category_id", "?category_id=0": "category_id",
		"?size=1000": "size", "?q=a%00b": "q", "?q=" + strings.Repeat("a", 256): "q"} {
		res := get("/api/services" + bad)
		fields, _ := res.JSON["error"].(map[string]any)["fields"].(map[string]any)
		if res.Status != http.StatusUnprocessableEntity || fields[field] == nil {
			t.Errorf("GET /api/services%s = %d %s; muốn 422 ở ô %s", bad, res.Status, res.Body, field)
		}
	}
	if res := get("/api/services?q=a%00b"); !strings.Contains(res.Body, "ký tự không hợp lệ") {
		t.Errorf("q có NUL: %s; muốn báo ký tự không hợp lệ (không phải độ dài)", res.Body)
	}
}

func TestServiceCatalogAPI_Detail(t *testing.T) {
	s := newAuthServer(t, nil)
	f := newCatalogFixture(t, s.db)
	res := testutil.Do(t, s.e, http.MethodGet, fmt.Sprintf("/api/services/%d", f.active.ID))
	fields, _ := res.JSON["form_fields"].([]any)
	if res.Status != http.StatusOK || len(fields) != 2 || res.JSON["category"].(map[string]any)["name"] != "Tư pháp" {
		t.Fatalf("chi tiết: %d %s; muốn 2 trường đang bật", res.Status, res.Body)
	}
	for _, f := range fields {
		field := f.(map[string]any)
		if field["key"] == "birth_weight" {
			t.Error("chi tiết công khai không được trả trường đang tắt")
		}
		if _, ok := field["active"]; ok {
			t.Errorf("trường %v lộ cờ active nội bộ", field["key"])
		}
	}
	if _, ok := res.JSON["is_active"]; ok {
		t.Error("chi tiết công khai lộ is_active")
	}
	for name, id := range map[string]string{"đang tắt": fmt.Sprint(f.inactive.ID), "đã xóa": fmt.Sprint(f.deleted.ID),
		"không có": "999999", "sai định dạng": "abc"} {
		if res := testutil.Do(t, s.e, http.MethodGet, "/api/services/"+id); res.Status != http.StatusNotFound {
			t.Errorf("dịch vụ %s: %d; muốn 404", name, res.Status)
		}
	}
}
