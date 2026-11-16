package server_test

import (
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestAdminApplicationAPI_OutOfScopeIs404(t *testing.T) {
	a := newAdminAppAPI(t)
	doc := a.addDocument(t, a.A1, "to-khai.pdf", "%PDF-1.4 noi dung")
	id := itoa(a.OtherB.ID)
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, adminAppsPath + "/" + id},
		{http.MethodPost, adminAppsPath + "/" + id + "/seen"},
		{http.MethodGet, adminAppsPath + "/" + itoa(a.A1.ID) + "/documents/" + itoa(doc)}, // người xem là StaffB
		{http.MethodGet, adminAppsPath + "/" + itoa(a.Deleted.ID)},
		{http.MethodGet, adminAppsPath + "/abc"},
		{http.MethodGet, adminAppsPath + "/999999"},
	} {
		if res := a.do(t, tc.method, a.StaffA2, tc.path); res.Status != http.StatusNotFound {
			t.Errorf("%s %s: %d, muốn 404", tc.method, tc.path, res.Status)
		}
	}
}

func TestAdminApplicationAPI_DocumentDownload(t *testing.T) {
	a := newAdminAppAPI(t)
	doc := a.addDocument(t, a.A1, "to-khai.pdf", "%PDF-1.4 noi dung")
	path := adminAppsPath + "/" + itoa(a.A1.ID) + "/documents/" + itoa(doc)
	for _, who := range []*models.StaffAccount{a.StaffA1, a.MgrA, a.Super} { // người giữ, quản lý phòng, super admin
		res := a.get(t, who, path)
		if res.Status != http.StatusOK || res.Body != "%PDF-1.4 noi dung" || res.Header.Get("X-Content-Type-Options") != "nosniff" ||
			res.Header.Get("Content-Disposition") == "" || res.Header.Get("Content-Disposition")[:10] != "attachment" {
			t.Errorf("%s: %d %q %v", who.Email, res.Status, res.Body, res.Header)
		}
	}
	if res := a.get(t, a.StaffA1, adminAppsPath+"/"+itoa(a.A1.ID)+"/documents/999999"); res.Status != http.StatusNotFound {
		t.Errorf("tài liệu không có: %d", res.Status)
	}
	if res := a.get(t, a.StaffA1, adminAppsPath+"/"+itoa(a.Returned.ID)+"/documents/"+itoa(doc)); res.Status != http.StatusNotFound {
		t.Errorf("tài liệu của hồ sơ khác: %d", res.Status)
	}
}

func TestAdminApplicationAPI_SeenAndUnseenCountFlow(t *testing.T) {
	a := newAdminAppAPI(t)
	count := func(who *models.StaffAccount) float64 {
		res := a.get(t, who, adminAppsPath+"/unseen-count")
		if res.Status != http.StatusOK {
			t.Fatalf("unseen-count: %d %s", res.Status, res.Body)
		}
		return res.JSON["count"].(float64)
	}
	if count(a.StaffA1) != 1 || count(a.MgrNoDept) != 0 || count(a.StaffB) != 2 {
		t.Fatalf("count ban đầu: A1=%v B=%v", count(a.StaffA1), count(a.StaffB))
	}
	seen := adminAppsPath + "/" + itoa(a.A1.ID) + "/seen"
	if res := a.do(t, http.MethodPost, a.MgrA, seen); res.Status != http.StatusNoContent || count(a.StaffA1) != 1 {
		t.Errorf("manager (không giữ) gọi seen: %d, count %v", res.Status, count(a.StaffA1))
	}
	for range 2 { // gọi lặp lại vẫn 204
		if res := a.do(t, http.MethodPost, a.StaffA1, seen); res.Status != http.StatusNoContent {
			t.Fatalf("seen: %d %s", res.Status, res.Body)
		}
	}
	if count(a.StaffA1) != 0 {
		t.Errorf("sau seen count = %v", count(a.StaffA1))
	}
	if res := a.get(t, a.StaffA1, adminAppsPath+"/"+itoa(a.A1.ID)); res.JSON["is_new"] != false {
		t.Errorf("detail sau seen: %s", res.Body)
	}
}

func TestAdminApplicationAPI_DeleteRBAC(t *testing.T) {
	a := newAdminAppAPI(t)
	path := adminAppsPath + "/" + itoa(a.Returned.ID)
	for _, who := range []*models.StaffAccount{a.StaffA1, a.MgrA} {
		if res := a.do(t, http.MethodDelete, who, path); res.Status != http.StatusForbidden {
			t.Errorf("%s xóa: %d, muốn 403", who.Email, res.Status)
		}
	}
	if res := a.do(t, http.MethodDelete, a.Super, adminAppsPath+"/"+itoa(a.A1.ID)); res.Status != http.StatusConflict {
		t.Errorf("xóa hồ sơ đang mở: %d, muốn 409", res.Status)
	}
	if res := a.do(t, http.MethodDelete, a.Super, path); res.Status != http.StatusNoContent {
		t.Fatalf("super admin xóa: %d %s", res.Status, res.Body)
	}
	if res := a.get(t, a.Super, path); res.Status != http.StatusNotFound {
		t.Errorf("đọc hồ sơ đã xóa: %d", res.Status)
	}
	if res := a.do(t, http.MethodDelete, a.Super, path); res.Status != http.StatusNotFound {
		t.Errorf("xóa lần hai: %d", res.Status)
	}
}

func TestAdminApplicationAPI_AuthGates(t *testing.T) {
	a := newAdminAppAPI(t)
	citizenToken, _ := a.registerAndLogin(t)
	for _, path := range []string{adminAppsPath, adminAppsPath + "/unseen-count", statusCountsPath, adminAppsPath + "/" + itoa(a.A1.ID)} {
		if res := testutil.Do(t, a.e, http.MethodGet, path, testutil.WithBearer(citizenToken)); res.Status != http.StatusUnauthorized {
			t.Errorf("token công dân %s: %d, muốn 401", path, res.Status)
		}
		if res := testutil.Do(t, a.e, http.MethodGet, path); res.Status != http.StatusUnauthorized {
			t.Errorf("không token %s: %d, muốn 401", path, res.Status)
		}
	}
	token := a.token(t, a.StaffA1)
	testutil.RequireOK(t, a.db.Model(a.StaffA1).Update("must_change_password", true))
	if res := testutil.Do(t, a.e, http.MethodGet, adminAppsPath, testutil.WithBearer(token)); res.Status != http.StatusForbidden {
		t.Errorf("phải đổi mật khẩu: %d, muốn 403", res.Status)
	}
}
