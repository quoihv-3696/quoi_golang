package services_test

import (
	"context"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestServiceTypeListAndGet_FiltersAndManagerScope(t *testing.T) {
	f := newServiceTypeFixture(t)
	ctx := context.Background()
	other := testutil.Department(t, f.db, "DL")
	own, err := f.svc.Create(ctx, f.request("CT-TT"))
	if err != nil {
		t.Fatal(err)
	}
	off := f.request("DV_50")
	off.Name = "Miễn 50% lệ phí"
	off.IsActive = false
	if _, err := f.svc.Create(ctx, off); err != nil {
		t.Fatal(err)
	}
	foreign := f.request("EVN-CAPMOI")
	foreign.DepartmentID = other.ID
	foreignRow, err := f.svc.Create(ctx, foreign)
	if err != nil {
		t.Fatal(err)
	}
	manager := testutil.Staff(t, f.db, "m@dvc.local", models.RoleManager, &f.department.ID)
	loose := testutil.Staff(t, f.db, "free@dvc.local", models.RoleManager, nil)
	page := pagination.Page{Page: 1, Size: 20}
	codes := func(viewer *models.StaffAccount, q services.ServiceTypeQuery) string {
		rows, total, err := f.svc.List(ctx, viewer, q, page)
		if err != nil {
			t.Fatal(err)
		}
		out := make([]string, len(rows))
		for i, r := range rows {
			out[i] = r.Code
		}
		if int(total) != len(rows) {
			t.Errorf("total = %d, số dòng = %d", total, len(rows))
		}
		return strings.Join(out, ",")
	}
	cases := []struct {
		name   string
		viewer *models.StaffAccount
		q      services.ServiceTypeQuery
		want   string
	}{
		{"super admin thấy tất cả", f.admin, services.ServiceTypeQuery{}, "CT-TT,DV_50,EVN-CAPMOI"},
		{"lọc phòng ban", f.admin, services.ServiceTypeQuery{DepartmentID: other.ID}, "EVN-CAPMOI"},
		{"lọc đang tắt", f.admin, services.ServiceTypeQuery{IsActive: ptr(false)}, "DV_50"},
		{"% là ký tự thường", f.admin, services.ServiceTypeQuery{Q: "50%"}, "DV_50"},
		{"_ là ký tự thường", f.admin, services.ServiceTypeQuery{Q: "V_"}, "DV_50"},
		{"manager chỉ phòng mình", manager, services.ServiceTypeQuery{}, "CT-TT,DV_50"},
		{"manager lọc phòng khác", manager, services.ServiceTypeQuery{DepartmentID: other.ID}, ""},
		{"manager chưa thuộc phòng", loose, services.ServiceTypeQuery{}, ""},
	}
	for _, tc := range cases {
		if got := codes(tc.viewer, tc.q); got != tc.want {
			t.Errorf("%s: %q; muốn %q", tc.name, got, tc.want)
		}
	}
	if _, err := f.svc.Get(ctx, manager, own.ID); err != nil {
		t.Errorf("manager xem dịch vụ phòng mình: %v", err)
	}
	_, err = f.svc.Get(ctx, manager, foreignRow.ID)
	wantAppErr(t, err, 404)
	_, _, err = f.svc.List(ctx, f.admin, services.ServiceTypeQuery{Q: "a\x00"}, page)
	wantAppErr(t, err, 422)
}
