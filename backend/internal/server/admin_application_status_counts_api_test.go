package server_test

import (
	"maps"
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

const statusCountsPath = adminAppsPath + "/status-counts"

// Một request trả đủ 5 trạng thái (thiếu hồ sơ là 0), tab mặc định và quyền tab như danh sách.
func TestAdminApplicationAPI_StatusCounts(t *testing.T) {
	a := newAdminAppAPI(t)
	counts := func(n map[string]float64) map[string]float64 {
		out := map[string]float64{"received": 0, "processing": 0, "supplement_required": 0, "approved": 0, "rejected": 0}
		maps.Copy(out, n)
		return out
	}
	for _, tc := range []struct {
		name string
		who  *models.StaffAccount
		path string
		want map[string]float64
	}{
		{"super admin mặc định all", a.Super, statusCountsPath, counts(map[string]float64{"received": 6, "approved": 1})},
		{"manager tab all", a.MgrA, statusCountsPath + "?tab=all", counts(map[string]float64{"received": 4, "approved": 1})},
		{"staff mặc định holding", a.StaffA1, statusCountsPath, counts(map[string]float64{"received": 1})},
		{"staff tab handled", a.StaffA1, statusCountsPath + "?tab=handled", counts(map[string]float64{"received": 1, "approved": 1})},
	} {
		res := a.get(t, tc.who, tc.path)
		if res.Status != http.StatusOK {
			t.Fatalf("%s: %d %s", tc.name, res.Status, res.Body)
		}
		got := map[string]float64{}
		for k, v := range res.JSON {
			got[k] = v.(float64)
		}
		if !maps.Equal(got, tc.want) {
			t.Errorf("%s: %v, muốn %v", tc.name, got, tc.want)
		}
	}
	for _, tc := range []struct {
		who  *models.StaffAccount
		path string
	}{
		{a.StaffA1, statusCountsPath + "?tab=all"}, // staff không có tab all, như danh sách
		{a.MgrA, statusCountsPath + "?tab=bogus"},
	} {
		if res := a.get(t, tc.who, tc.path); res.Status != http.StatusUnprocessableEntity {
			t.Errorf("%s %s: %d, muốn 422", tc.who.Email, tc.path, res.Status)
		}
	}
}
