package services_test

import (
	"context"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// spyCatalog đếm số lần invalidate cache danh mục.
type spyCatalog struct{ n int }

func (s *spyCatalog) Invalidate(context.Context) { s.n++ }

// Đủ 8 thay đổi hiển thị trên danh mục công khai (nhóm, dịch vụ: tạo / sửa / xóa; phòng ban: sửa / xóa) invalidate đúng
// một lần sau khi thành công. Thao tác bị từ chối không invalidate; tạo phòng ban (chưa có dịch vụ) không cần.
func TestCatalogInvalidation_EveryCatalogMutation(t *testing.T) {
	f := newServiceTypeFixture(t)
	ctx := context.Background()
	spy := &spyCatalog{}
	activity := services.NewActivityLogService(repository.NewActivityLogRepository(f.db))
	store := repository.NewServiceTypeStore(f.db)
	categories := services.NewServiceCategoryService(store, activity, spy)
	types := services.NewServiceTypeService(store, activity, spy)
	departments := services.NewDepartmentService(repository.NewDepartmentStore(f.db), activity, spy)

	want := 0
	step := func(name string, err error, invalidates bool) {
		t.Helper()
		if invalidates {
			want++
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		} else if err == nil {
			t.Fatalf("%s: muốn bị từ chối", name)
		}
		if spy.n != want {
			t.Fatalf("%s: invalidate %d lần; muốn %d", name, spy.n, want)
		}
	}

	_, err := categories.Create(ctx, dto.ServiceCategoryRequest{Code: "", Name: "Thiếu mã"})
	step("tạo nhóm sai", err, false)
	cat, err := categories.Create(ctx, dto.ServiceCategoryRequest{Code: "HT", Name: "Hộ tịch"})
	step("tạo nhóm", err, true)
	stale := cat.UpdatedAt.Add(-time.Second)
	_, err = categories.Update(ctx, cat.ID, dto.UpdateServiceCategoryRequest{
		ServiceCategoryRequest: dto.ServiceCategoryRequest{Code: "HT", Name: "Hộ tịch mới"}, UpdatedAt: &stale})
	step("sửa nhóm với bản cũ", err, false)
	_, err = categories.Update(ctx, cat.ID, dto.UpdateServiceCategoryRequest{
		ServiceCategoryRequest: dto.ServiceCategoryRequest{Code: "HT", Name: "Hộ tịch mới"}, UpdatedAt: &cat.UpdatedAt})
	step("sửa nhóm", err, true)
	step("xóa nhóm", categories.Delete(ctx, cat.ID), true)

	req := f.request("DV-1")
	svc, err := types.Create(ctx, req)
	step("tạo dịch vụ", err, true)
	req.Name = "Dịch vụ đổi tên"
	_, err = types.Update(ctx, svc.ID, freshService(t, f.db, svc.ID, req))
	step("sửa dịch vụ", err, true)
	step("xóa dịch vụ", types.Delete(ctx, svc.ID), true)
	step("xóa dịch vụ không tồn tại", types.Delete(ctx, svc.ID+1000), false)

	dept, err := departments.Create(ctx, dto.DepartmentRequest{Code: "PB", Name: "Phòng mới"})
	if err != nil || spy.n != want {
		t.Fatalf("tạo phòng ban: err %v, invalidate %d lần; muốn không invalidate", err, spy.n)
	}
	_, err = departments.Update(ctx, dept.ID, fresh(t, f.db, dept.ID, dto.DepartmentRequest{Code: "PB", Name: "Phòng đổi tên"}))
	step("sửa phòng ban", err, true)
	step("xóa phòng ban", departments.Delete(ctx, dept.ID), true)
}
