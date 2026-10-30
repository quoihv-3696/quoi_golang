package services_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestCategoryCreate_ValidatesAndNormalizes(t *testing.T) {
	f := newServiceTypeFixture(t)
	ctx := context.Background()
	cases := []struct {
		req   dto.ServiceCategoryRequest
		field string
	}{
		{dto.ServiceCategoryRequest{Code: "", Name: "A"}, "code"},
		{dto.ServiceCategoryRequest{Code: "Cư trú", Name: "A"}, "code"},
		{dto.ServiceCategoryRequest{Code: "X", Name: " "}, "name"},
		{dto.ServiceCategoryRequest{Code: "X", Name: strings.Repeat("ă", 256)}, "name"},
		{dto.ServiceCategoryRequest{Code: "X", Name: "A", Description: ptr("a\x00")}, "description"},
		{dto.ServiceCategoryRequest{Code: "X", Name: "A", Description: ptr(strings.Repeat("a", 1001))}, "description"},
		{dto.ServiceCategoryRequest{Code: "X", Name: "A", SortOrder: -1}, "sort_order"},
		{dto.ServiceCategoryRequest{Code: "X", Name: "A", SortOrder: 10000}, "sort_order"},
	}
	for _, tc := range cases {
		_, err := f.categories.Create(ctx, tc.req)
		if appErr := wantAppErr(t, err, 422); appErr.Fields[tc.field] == "" {
			t.Errorf("%+v: fields = %v; muốn lỗi ở %s", tc.req, appErr.Fields, tc.field)
		}
	}

	row, err := f.categories.Create(ctx, dto.ServiceCategoryRequest{Code: " GT ", Name: " Giao thông ", Description: ptr("  "), SortOrder: 4})
	if err != nil {
		t.Fatal(err)
	}
	if row.Code != "GT" || row.Name != "Giao thông" || row.Description != nil || row.SortOrder != 4 {
		t.Errorf("phải bỏ khoảng trắng, mô tả rỗng lưu NULL: %+v", row.ServiceCategory)
	}
	_, err = f.categories.Create(ctx, dto.ServiceCategoryRequest{Code: "gt", Name: "Trùng"})
	if appErr := wantAppErr(t, err, 409); appErr.Fields["code"] == "" {
		t.Errorf("trùng mã khác hoa thường: fields = %v; muốn lỗi ở code", appErr.Fields)
	}
	if logCount(t, f.db, models.ActionServiceCategoryCreate, row.ID) != 1 {
		t.Error("tạo nhóm phải ghi service_category.create")
	}
}

func TestCategoryUpdate_RequiresFreshUpdatedAt(t *testing.T) {
	f := newServiceTypeFixture(t)
	ctx := context.Background()
	req := dto.ServiceCategoryRequest{Code: "CT", Name: "Cư trú mới", SortOrder: 2}

	_, err := f.categories.Update(ctx, f.category.ID, dto.UpdateServiceCategoryRequest{ServiceCategoryRequest: req})
	if appErr := wantAppErr(t, err, 422); appErr.Fields["updated_at"] == "" {
		t.Errorf("thiếu updated_at: fields = %v", appErr.Fields)
	}
	// Lệch hẳn 1 giây: API so tới micro giây, trừ 1ns trên mốc nano giây (Linux) vẫn có thể bằng bản đang lưu.
	stale := f.category.UpdatedAt.Add(-time.Second)
	_, err = f.categories.Update(ctx, f.category.ID, dto.UpdateServiceCategoryRequest{ServiceCategoryRequest: req, UpdatedAt: &stale})
	wantAppErr(t, err, 409)
	row, err := f.categories.Update(ctx, f.category.ID, dto.UpdateServiceCategoryRequest{ServiceCategoryRequest: req,
		UpdatedAt: &f.category.UpdatedAt})
	if err != nil {
		t.Fatal(err)
	}
	if row.Name != "Cư trú mới" || row.SortOrder != 2 || logCount(t, f.db, models.ActionServiceCategoryUpdate, f.category.ID) != 1 {
		t.Errorf("sửa nhóm = %+v; muốn đổi tên, thứ tự và ghi log", row.ServiceCategory)
	}
	_, err = f.categories.Update(ctx, 999999, dto.UpdateServiceCategoryRequest{ServiceCategoryRequest: req, UpdatedAt: &stale})
	wantAppErr(t, err, 404)
}

// Nhóm còn dịch vụ chưa xóa (kể cả đang tắt) không xóa được; dịch vụ đã xóa mềm không chặn và mã nhóm dùng lại được.
func TestCategoryDelete_BlockedByServicesThenFreesCode(t *testing.T) {
	f := newServiceTypeFixture(t)
	ctx := context.Background()
	service := testutil.ServiceType(t, f.db, "CT-TT", f.department.ID)
	f.db.Model(service).Updates(map[string]any{"category_id": f.category.ID, "is_active": false})

	err := f.categories.Delete(ctx, f.category.ID)
	if appErr := wantAppErr(t, err, 409); !strings.Contains(appErr.Message, "1 dịch vụ") {
		t.Errorf("thông báo %q phải nêu số dịch vụ", appErr.Message)
	}
	f.db.Delete(service)
	if err := f.categories.Delete(ctx, f.category.ID); err != nil {
		t.Fatal(err)
	}
	if reload(t, f.db, f.category, f.category.ID); !f.category.DeletedAt.Valid {
		t.Error("nhóm phải được xóa mềm")
	}
	if _, err := f.categories.Create(ctx, dto.ServiceCategoryRequest{Code: "ct", Name: "Lập lại mã"}); err != nil {
		t.Errorf("mã của nhóm đã xóa phải dùng lại được: %v", err)
	}
	wantAppErr(t, f.categories.Delete(ctx, f.category.ID), 404)
	if logCount(t, f.db, models.ActionServiceCategoryDelete, f.category.ID) != 1 {
		t.Error("xóa nhóm phải ghi service_category.delete")
	}
}

func TestCategoryList_SortedWithServiceCount(t *testing.T) {
	f := newServiceTypeFixture(t)
	ctx := context.Background()
	for _, req := range []dto.ServiceCategoryRequest{{Code: "B", Name: "Bê", SortOrder: 1}, {Code: "A", Name: "A", SortOrder: 1}} {
		if _, err := f.categories.Create(ctx, req); err != nil {
			t.Fatal(err)
		}
	}
	kept := testutil.ServiceType(t, f.db, "S1", f.department.ID)
	gone := testutil.ServiceType(t, f.db, "S2", f.department.ID)
	f.db.Model(&models.ServiceType{}).Where("id IN ?", []uint{kept.ID, gone.ID}).Update("category_id", f.category.ID)
	f.db.Delete(gone)

	rows, err := f.categories.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	for _, r := range rows {
		codes = append(codes, r.Code)
		if r.Code == "CT" && r.ServiceCount != 1 {
			t.Errorf("nhóm CT đếm %d dịch vụ; muốn 1 (bỏ dịch vụ đã xóa)", r.ServiceCount)
		}
	}
	// CT (thứ tự 0) trước; cùng thứ tự 1 thì theo tên; nhóm riêng của testutil.ServiceType (thứ tự 0, tên "Lĩnh vực ...").
	if strings.Join(codes, ",") != "CT,C-S1,C-S2,A,B" {
		t.Errorf("thứ tự nhóm = %v; muốn theo sort_order rồi tên", codes)
	}
}
