package server_test

import (
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

func TestAdminApplicationAPI_EachRoleSeesItsScope(t *testing.T) {
	a := newAdminAppAPI(t)
	cases := []struct {
		name string
		who  *models.StaffAccount
		path string
		want []*models.Application
	}{
		{"super admin mặc định all", a.Super, "", []*models.Application{a.Returned, a.MgrHeld, a.OtherB, a.Moved, a.Unassigned, a.A2, a.A1}},
		{"manager tab all", a.MgrA, "?tab=all", []*models.Application{a.Returned, a.MgrHeld, a.Unassigned, a.A2, a.A1}},
		{"manager mặc định holding", a.MgrA, "", []*models.Application{a.MgrHeld}},
		{"staff A1 đang xử lý", a.StaffA1, "", []*models.Application{a.A1}},
		{"staff A1 đã xử lý (gồm hồ sơ đã trả còn giữ)", a.StaffA1, "?tab=handled", []*models.Application{a.Returned, a.Moved}},
		{"staff A2", a.StaffA2, "", []*models.Application{a.A2}},
		{"staff B đang xử lý", a.StaffB, "?tab=holding", []*models.Application{a.OtherB, a.Moved}},
		{"staff B đã xử lý", a.StaffB, "?tab=handled", []*models.Application{a.MgrHeld}},
		{"manager không phòng", a.MgrNoDept, "", nil},
	}
	for _, tc := range cases {
		if got := codes(t, a.get(t, tc.who, adminAppsPath+tc.path)); !sameStrings(got, codesOf(tc.want...)) {
			t.Errorf("%s: %v, muốn %v", tc.name, got, codesOf(tc.want...))
		}
	}
}

func TestAdminApplicationAPI_ListShapeFiltersAndErrors(t *testing.T) {
	a := newAdminAppAPI(t)
	res := a.get(t, a.StaffA1, adminAppsPath+"?tab=handled")
	row := res.JSON["data"].([]any)[1].(map[string]any) // [0] là Returned (thao tác cuối muộn hơn)
	last := row["my_last_action"].(map[string]any)
	if row["code"] != a.Moved.Code || row["service"].(map[string]any)["name"] != a.SvcB.Name || row["department"] != a.DeptB.Name ||
		row["citizen"].(map[string]any)["full_name"] != "Công dân mẫu" || row["assignee"].(map[string]any)["full_name"] != a.StaffB.FullName ||
		row["status_name"] != "Đã tiếp nhận" || row["is_new"] != false || row["received_at"] != nil ||
		last["action"] != "forward" || last["recipient"].(map[string]any)["full_name"] != a.StaffB.FullName {
		t.Errorf("dòng handled = %v", row)
	}
	meta := res.JSON["meta"].(map[string]any)
	if meta["total"] != 2.0 || meta["page"] != 1.0 {
		t.Errorf("meta = %v", meta)
	}
	holding := a.get(t, a.StaffA1, adminAppsPath).JSON["data"].([]any)
	if first := holding[0].(map[string]any); len(holding) != 1 || first["is_new"] != true || first["received_at"] == nil ||
		first["my_last_action"] != nil {
		t.Errorf("dòng holding: %v", holding)
	}
	if got := codes(t, a.get(t, a.Super, adminAppsPath+"?service_type_id="+itoa(a.SvcB.ID)+"&assignee_id="+itoa(a.StaffB.ID))); len(got) != 2 {
		t.Errorf("lọc dịch vụ + người giữ: %v", got)
	}
	if got := codes(t, a.get(t, a.Super, adminAppsPath+"?page=2&size=3")); len(got) != 3 {
		t.Errorf("trang 2: %v", got)
	}
	for _, q := range []string{"?tab=bogus", "?status=x", "?from=2026-13-01", "?to=abc", "?from=2026-10-05&to=2026-10-01",
		"?service_type_id=abc", "?assignee_id=0", "?page=0", "?size=101"} {
		if res := a.get(t, a.Super, adminAppsPath+q); res.Status != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d, muốn 422", q, res.Status)
		}
	}
	if res := a.get(t, a.StaffA1, adminAppsPath+"?tab=all"); res.Status != http.StatusUnprocessableEntity {
		t.Errorf("staff tab=all: %d, muốn 422", res.Status)
	}
}

func TestAdminApplicationAPI_DetailShape(t *testing.T) {
	a := newAdminAppAPI(t)
	res := a.get(t, a.StaffA1, adminAppsPath+"/"+itoa(a.A1.ID))
	if res.Status != http.StatusOK {
		t.Fatalf("detail: %d %s", res.Status, res.Body)
	}
	citizen := res.JSON["citizen"].(map[string]any)
	timeline := res.JSON["timeline"].([]any)
	allowed := res.JSON["allowed_actions"].([]any)
	if res.JSON["code"] != a.A1.Code || citizen["citizen_id_number"] == "" || citizen["phone"] == "" || citizen["email"] == "" ||
		res.JSON["is_new"] != true || len(allowed) == 0 || len(timeline) != 1 ||
		timeline[0].(map[string]any)["recipient"].(map[string]any)["full_name"] != a.StaffA1.FullName {
		t.Errorf("detail = %s", res.Body)
	}
	viewer := a.get(t, a.StaffA1, adminAppsPath+"/"+itoa(a.Moved.ID))
	if viewer.JSON["is_new"] != false || len(viewer.JSON["allowed_actions"].([]any)) != 0 || len(viewer.JSON["timeline"].([]any)) != 2 {
		t.Errorf("người chỉ xem = %s", viewer.Body)
	}
}
