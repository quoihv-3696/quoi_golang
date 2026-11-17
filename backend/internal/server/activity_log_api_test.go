package server_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// vietnamDate là ngày YYYY-MM-DD theo giờ Việt Nam, lệch days ngày so với hôm nay.
func vietnamDate(days int) string {
	return time.Now().In(time.FixedZone("UTC+7", 7*60*60)).AddDate(0, 0, days).Format("2006-01-02")
}

// listLogs gọi API danh sách nhật ký và trả mảng data; dừng test nếu không phải 200.
func listLogs(t *testing.T, s authServer, token, query string) []map[string]any {
	t.Helper()
	res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/activity-logs"+query, testutil.WithBearer(token))
	if res.Status != http.StatusOK {
		t.Fatalf("GET activity-logs%s: %d %s", query, res.Status, res.Body)
	}
	var logs []map[string]any
	for _, item := range res.JSON["data"].([]any) {
		logs = append(logs, item.(map[string]any))
	}
	return logs
}

// Đăng nhập của công dân và cán bộ (đúng lẫn sai) hiện trên danh sách, mới nhất trước, đúng người thực hiện và IP.
func TestActivityLogAPI_LoginsAppearNewestFirst(t *testing.T) {
	s := newAuthServer(t, nil)
	admin := createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	_, citizenID := s.registerAndLogin(t)
	s.loginStaff(t, "admin@dvc.local", "sai-mat-khau", testutil.WithRemoteAddr("198.51.100.4:5000"))
	token := s.staffToken(t, "admin@dvc.local")

	logs := listLogs(t, s, token, "")
	if len(logs) != 4 {
		t.Fatalf("có %d dòng; muốn 4: %v", len(logs), logs)
	}
	adminLogin, failed, citizenLogin, register := logs[0], logs[1], logs[2], logs[3]
	if register["action"] != models.ActionCitizenRegister || register["actor_type"] != "citizen" || register["actor_id"] != float64(citizenID) {
		t.Errorf("đăng ký công dân: %v", register)
	}
	if adminLogin["action"] != models.ActionAuthLogin || adminLogin["actor_type"] != "staff" ||
		adminLogin["actor_id"] != float64(admin.ID) || adminLogin["actor_name"] != admin.FullName {
		t.Errorf("đăng nhập admin: %v", adminLogin)
	}
	if failed["action"] != models.ActionAuthLoginFailed || failed["actor_type"] != nil || failed["actor_name"] != nil ||
		failed["entity_id"] != float64(admin.ID) || failed["ip_address"] != "198.51.100.4" {
		t.Errorf("đăng nhập sai: %v; muốn không có actor, entity là tài khoản, IP kết nối", failed)
	}
	if citizenLogin["actor_type"] != "citizen" || citizenLogin["actor_id"] != float64(citizenID) {
		t.Errorf("đăng nhập công dân: %v", citizenLogin)
	}

	filtered := listLogs(t, s, token, "?action=auth.login&actor_type=citizen&from="+vietnamDate(0)+"&to="+vietnamDate(0))
	if len(filtered) != 1 || filtered[0]["actor_id"] != float64(citizenID) {
		t.Errorf("lọc đăng nhập của công dân hôm nay: %v", filtered)
	}
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/activity-logs?actor_type=robot&size=500", testutil.WithBearer(token)); res.Status != http.StatusUnprocessableEntity {
		t.Errorf("bộ lọc sai: %d %s; muốn 422", res.Status, res.Body)
	}

	// Cán bộ và công dân có thể trùng ID: lọc theo actor_id phải kèm actor_type.
	byID := listLogs(t, s, token, fmt.Sprintf("?actor_type=staff&actor_id=%d", admin.ID))
	if len(byID) != 1 || byID[0]["actor_type"] != "staff" || byID[0]["actor_id"] != float64(admin.ID) {
		t.Errorf("lọc theo cán bộ #%d: %v", admin.ID, byID)
	}
	res := testutil.Do(t, s.e, http.MethodGet, fmt.Sprintf("/api/admin/activity-logs?actor_id=%d", admin.ID), testutil.WithBearer(token))
	errBody, _ := res.JSON["error"].(map[string]any)
	if fields, _ := errBody["fields"].(map[string]any); res.Status != http.StatusUnprocessableEntity || fields["actor_id"] == nil {
		t.Errorf("actor_id thiếu actor_type: %d %s; muốn 422 ở actor_id", res.Status, res.Body)
	}
}

func TestActivityLogAPI_ActionsCatalog(t *testing.T) {
	s := newAuthServer(t, nil)
	createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	res := testutil.Do(t, s.e, http.MethodGet, "/api/admin/activity-logs/actions", testutil.WithBearer(s.staffToken(t, "admin@dvc.local")))
	want := models.ActivityActions()
	got, _ := res.JSON["data"].([]any)
	if res.Status != http.StatusOK || len(got) != len(want) {
		t.Fatalf("catalog: %d %s", res.Status, res.Body)
	}
	for i, item := range got {
		if a := item.(map[string]any); a["code"] != want[i].Code || a["label"] != want[i].Label {
			t.Errorf("catalog[%d] = %v; muốn %+v", i, a, want[i])
		}
	}
}

// Purge xóa log cũ hơn mốc, để lại dòng activity_log.purge của super admin; mốc chưa đủ 30 ngày thì 422.
func TestActivityLogAPI_PurgeOldLogs(t *testing.T) {
	s := newAuthServer(t, nil)
	admin := createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	token := s.staffToken(t, "admin@dvc.local")
	for _, days := range []int{-90, -45} {
		s.db.Create(&models.ActivityLog{Action: models.ActionAuthLogin, Description: "cũ", CreatedAt: time.Now().AddDate(0, 0, days)})
	}

	tooRecent := testutil.Do(t, s.e, http.MethodDelete, "/api/admin/activity-logs?before="+vietnamDate(-services.ActivityLogRetentionDays+1),
		testutil.WithBearer(token))
	if tooRecent.Status != http.StatusUnprocessableEntity {
		t.Errorf("before chưa đủ 30 ngày: %d %s; muốn 422", tooRecent.Status, tooRecent.Body)
	}
	res := testutil.Do(t, s.e, http.MethodDelete, "/api/admin/activity-logs?before="+vietnamDate(-services.ActivityLogRetentionDays),
		testutil.WithBearer(token))
	if res.Status != http.StatusOK || res.JSON["deleted"] != float64(2) {
		t.Fatalf("purge: %d %s; muốn xóa 2", res.Status, res.Body)
	}
	logs := listLogs(t, s, token, "")
	if len(logs) != 2 || logs[0]["action"] != models.ActionActivityLogPurge || logs[0]["actor_id"] != float64(admin.ID) ||
		logs[1]["action"] != models.ActionAuthLogin {
		t.Errorf("sau purge: %v; muốn dòng purge của admin và dòng đăng nhập hôm nay", logs)
	}
}

// Chỉ super admin dùng được; tài khoản chưa đổi mật khẩu bắt buộc cũng bị chặn.
func TestActivityLogAPI_OnlySuperAdmin(t *testing.T) {
	s := newAuthServer(t, nil)
	createStaff(t, s.db, "staff@dvc.local", models.RoleStaff, nil)
	createStaff(t, s.db, "manager@dvc.local", models.RoleManager, nil)
	createStaff(t, s.db, "moi.cap@dvc.local", models.RoleSuperAdmin, func(a *models.StaffAccount) { a.MustChangePassword = true })
	citizenToken, _ := s.registerAndLogin(t)
	routes := []struct{ method, path string }{
		{http.MethodGet, "/api/admin/activity-logs"},
		{http.MethodGet, "/api/admin/activity-logs/actions"},
		{http.MethodDelete, "/api/admin/activity-logs?before=2020-01-01"},
	}
	callers := []struct {
		name string
		opts []testutil.Option
		want int
	}{
		{"cán bộ", []testutil.Option{testutil.WithBearer(s.staffToken(t, "staff@dvc.local"))}, http.StatusForbidden},
		{"trưởng phòng", []testutil.Option{testutil.WithBearer(s.staffToken(t, "manager@dvc.local"))}, http.StatusForbidden},
		{"super admin chưa đổi mật khẩu", []testutil.Option{testutil.WithBearer(s.staffToken(t, "moi.cap@dvc.local"))}, http.StatusForbidden},
		{"token công dân", []testutil.Option{testutil.WithBearer(citizenToken)}, http.StatusUnauthorized},
		{"chưa đăng nhập", nil, http.StatusUnauthorized},
	}
	for _, r := range routes {
		for _, c := range callers {
			if res := testutil.Do(t, s.e, r.method, r.path, c.opts...); res.Status != c.want {
				t.Errorf("%s %s (%s) = %d %s; muốn %d", r.method, r.path, c.name, res.Status, res.Body, c.want)
			}
		}
	}
}

// Đăng xuất ghi log có tên người thực hiện dù route đăng xuất không đọc tài khoản.
func TestActivityLogAPI_LogoutIsLogged(t *testing.T) {
	s := newAuthServer(t, nil)
	admin := createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	if res := testutil.Do(t, s.e, http.MethodPost, "/api/admin/auth/logout", testutil.WithBearer(s.staffToken(t, "admin@dvc.local")), clientHeader); res.Status != http.StatusNoContent {
		t.Fatalf("đăng xuất: %d %s", res.Status, res.Body)
	}
	logs := listLogs(t, s, s.staffToken(t, "admin@dvc.local"), "?action=auth.logout")
	if len(logs) != 1 || logs[0]["actor_name"] != admin.FullName || logs[0]["actor_id"] != float64(admin.ID) {
		t.Errorf("log đăng xuất: %v", logs)
	}
}
