package services_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/formschema"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestServiceTypeCreate_ValidatesEachField(t *testing.T) {
	f := newServiceTypeFixture(t)
	ctx := context.Background()
	cases := []struct {
		name  string
		edit  func(r *dto.ServiceTypeRequest)
		field string
	}{
		{"mã rỗng", func(r *dto.ServiceTypeRequest) { r.Code = " " }, "code"},
		{"mã có dấu cách", func(r *dto.ServiceTypeRequest) { r.Code = "CT TT" }, "code"},
		{"tên rỗng", func(r *dto.ServiceTypeRequest) { r.Name = "" }, "name"},
		{"tên quá dài", func(r *dto.ServiceTypeRequest) { r.Name = strings.Repeat("ă", 256) }, "name"},
		{"mô tả có NUL", func(r *dto.ServiceTypeRequest) { r.Description = ptr("a\x00") }, "description"},
		{"ghi chú quá dài", func(r *dto.ServiceTypeRequest) { r.Requirements = ptr(strings.Repeat("a", 5001)) }, "requirements"},
		{"thiếu nhóm", func(r *dto.ServiceTypeRequest) { r.CategoryID = 0 }, "category_id"},
		{"thiếu phòng ban", func(r *dto.ServiceTypeRequest) { r.DepartmentID = 0 }, "department_id"},
		{"thời hạn 0 ngày", func(r *dto.ServiceTypeRequest) { r.ProcessingTimeDays = 0 }, "processing_time_days"},
		{"thời hạn quá 365 ngày", func(r *dto.ServiceTypeRequest) { r.ProcessingTimeDays = 366 }, "processing_time_days"},
		{"lệ phí âm", func(r *dto.ServiceTypeRequest) { r.Fee = -1 }, "fee"},
		{"lệ phí quá lớn", func(r *dto.ServiceTypeRequest) { r.Fee = 1_000_000_001 }, "fee"},
		{"form sai", func(r *dto.ServiceTypeRequest) { r.FormFields[1].Options = []string{"x"} }, "form_fields[1].options"},
		{"nhóm không tồn tại", func(r *dto.ServiceTypeRequest) { r.CategoryID = 999999 }, "category_id"},
		{"phòng ban không tồn tại", func(r *dto.ServiceTypeRequest) { r.DepartmentID = 999999 }, "department_id"},
	}
	for _, tc := range cases {
		req := f.request("CT-TT")
		tc.edit(&req)
		_, err := f.svc.Create(ctx, req)
		if appErr := wantAppErr(t, err, 422); appErr.Fields[tc.field] == "" {
			t.Errorf("%s: fields = %v; muốn lỗi ở %s", tc.name, appErr.Fields, tc.field)
		}
	}
	deleted := testutil.Department(t, f.db, "OLD")
	f.db.Delete(deleted)
	req := f.request("CT-TT")
	req.DepartmentID = deleted.ID
	if appErr := wantAppErr(t, func() error { _, err := f.svc.Create(ctx, req); return err }(), 422); appErr.Fields["department_id"] == "" {
		t.Errorf("phòng ban đã xóa: fields = %v", appErr.Fields)
	}
	var n int64
	f.db.Model(&models.ServiceType{}).Count(&n)
	if n != 0 {
		t.Errorf("dữ liệu sai vẫn tạo %d dịch vụ", n)
	}
}

func TestServiceTypeCreate_StoresNormalizedFormAndRejectsDuplicateCode(t *testing.T) {
	f := newServiceTypeFixture(t)
	ctx := context.Background()
	req := f.request(" CT-TT ")
	req.Description = ptr("  ")
	req.FormFields[0].Label = "  Địa chỉ  "
	row, err := f.svc.Create(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	var stored []formschema.Field
	if err := json.Unmarshal(row.FormFields, &stored); err != nil {
		t.Fatal(err)
	}
	if row.Code != "CT-TT" || row.Description != nil || len(stored) != 2 || stored[0].Label != "Địa chỉ" ||
		stored[0].Active == nil || !*stored[0].Active || !stored[1].Multiple {
		t.Errorf("dịch vụ lưu = %+v, form = %+v; muốn đã chuẩn hóa, active luôn có", row.ServiceType, stored)
	}
	if row.CategoryName != "Cư trú" || row.DepartmentName != "Phòng CAP" {
		t.Errorf("tên nhóm / phòng ban = %q / %q", row.CategoryName, row.DepartmentName)
	}
	_, err = f.svc.Create(ctx, f.request("ct-tt"))
	if appErr := wantAppErr(t, err, 409); appErr.Fields["code"] == "" {
		t.Errorf("trùng mã khác hoa thường: fields = %v", appErr.Fields)
	}
	if err := f.svc.Delete(ctx, row.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Create(ctx, f.request("ct-tt")); err != nil {
		t.Errorf("mã của dịch vụ đã xóa phải dùng lại được: %v", err)
	}
	if logCount(t, f.db, models.ActionServiceTypeCreate, row.ID) != 1 {
		t.Error("tạo dịch vụ phải ghi service_type.create")
	}
}

func TestServiceTypeUpdate_RequiresFreshUpdatedAt(t *testing.T) {
	f := newServiceTypeFixture(t)
	ctx := context.Background()
	row, err := f.svc.Create(ctx, f.request("CT-TT"))
	if err != nil {
		t.Fatal(err)
	}
	req := f.request("CT-TT")
	req.Name = "Đăng ký thường trú"
	_, err = f.svc.Update(ctx, row.ID, dto.UpdateServiceTypeRequest{ServiceTypeRequest: req})
	if appErr := wantAppErr(t, err, 422); appErr.Fields["updated_at"] == "" {
		t.Errorf("thiếu updated_at: fields = %v", appErr.Fields)
	}
	// Lệch hẳn 1 giây: API so tới micro giây, trừ 1ns trên mốc nano giây (Linux) vẫn có thể bằng bản đang lưu.
	stale := row.UpdatedAt.Add(-time.Second)
	_, err = f.svc.Update(ctx, row.ID, dto.UpdateServiceTypeRequest{ServiceTypeRequest: req, UpdatedAt: &stale})
	wantAppErr(t, err, 409)
	updated, err := f.svc.Update(ctx, row.ID, freshService(t, f.db, row.ID, req))
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Đăng ký thường trú" || logCount(t, f.db, models.ActionServiceTypeUpdate, row.ID) != 1 {
		t.Errorf("sửa dịch vụ = %q; muốn đổi tên và ghi log", updated.Name)
	}
	_, err = f.svc.Update(ctx, 999999, freshService(t, f.db, row.ID, req))
	wantAppErr(t, err, 404)
	req.CategoryID = 999999 // dịch vụ không có thì 404 trước, không kiểm nhóm / phòng ban
	_, err = f.svc.Update(ctx, 999999, freshService(t, f.db, row.ID, req))
	wantAppErr(t, err, 404)
}

// Dịch vụ của phòng đã xóa (đã tắt) vẫn xóa được; sửa thì phải chuyển sang phòng còn hoạt động.
func TestServiceType_DeletedDepartment(t *testing.T) {
	f := newServiceTypeFixture(t)
	ctx := context.Background()
	kept, err := f.svc.Create(ctx, f.request("CT-TT"))
	if err != nil {
		t.Fatal(err)
	}
	gone, err := f.svc.Create(ctx, f.request("CT-XN"))
	if err != nil {
		t.Fatal(err)
	}
	f.db.Delete(f.department)

	_, err = f.svc.Update(ctx, kept.ID, freshService(t, f.db, kept.ID, f.request("CT-TT")))
	if appErr := wantAppErr(t, err, 422); appErr.Fields["department_id"] == "" {
		t.Errorf("sửa giữ phòng đã xóa: fields = %v; muốn lỗi ở department_id", appErr.Fields)
	}
	req := f.request("CT-TT")
	req.DepartmentID = testutil.Department(t, f.db, "DL").ID
	if _, err := f.svc.Update(ctx, kept.ID, freshService(t, f.db, kept.ID, req)); err != nil {
		t.Errorf("chuyển sang phòng còn hoạt động: %v", err)
	}
	if err := f.svc.Delete(ctx, gone.ID); err != nil {
		t.Errorf("xóa dịch vụ của phòng đã xóa: %v", err)
	}
}

// Đổi phòng ban bỏ mọi cán bộ phụ trách cũ (họ thuộc phòng cũ), mỗi người một log; giữ phòng thì giữ phụ trách.
func TestServiceTypeUpdate_DepartmentMoveDropsAssignees(t *testing.T) {
	f := newServiceTypeFixture(t)
	ctx := context.Background()
	row, err := f.svc.Create(ctx, f.request("CT-TT"))
	if err != nil {
		t.Fatal(err)
	}
	a := testutil.Staff(t, f.db, "a@dvc.local", models.RoleStaff, &f.department.ID)
	b := testutil.Staff(t, f.db, "b@dvc.local", models.RoleManager, &f.department.ID)
	testutil.Assign(t, f.db, a.ID, row.ID)
	testutil.Assign(t, f.db, b.ID, row.ID)
	open := testutil.Application(t, f.db, &row.ServiceType, &a.ID, false)

	if _, err := f.svc.Update(ctx, row.ID, freshService(t, f.db, row.ID, f.request("CT-TT"))); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.assignees.List(ctx, f.admin, row.ID); len(got) != 2 {
		t.Fatalf("giữ phòng ban: còn %d cán bộ phụ trách, muốn 2", len(got))
	}

	other := testutil.Department(t, f.db, "DL")
	req := f.request("CT-TT")
	req.DepartmentID = other.ID
	moved, err := f.svc.Update(ctx, row.ID, freshService(t, f.db, row.ID, req))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := f.assignees.List(ctx, f.admin, row.ID); len(got) != 0 || moved.DepartmentID != other.ID || moved.AssigneeCount != 0 {
		t.Errorf("chuyển phòng: còn %d phụ trách, phòng %d; muốn 0 và phòng mới", len(got), moved.DepartmentID)
	}
	if n := logCount(t, f.db, models.ActionServiceUnassign, row.ID); n != 2 {
		t.Errorf("số log service.unassign = %d, muốn 2", n)
	}
	if reload(t, f.db, open, open.ID); open.DepartmentID != f.department.ID {
		t.Error("hồ sơ đã nộp phải giữ phòng ban lúc nộp")
	}
}
