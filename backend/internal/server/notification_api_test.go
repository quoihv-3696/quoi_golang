package server_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

const notificationsPath = "/api/me/notifications"

// seedNotifications tạo n thông báo "received" cho công dân (cũ → mới), thông báo đầu gắn hồ sơ app (nếu khác nil).
func seedNotifications(t *testing.T, s authServer, citizenID uint, appID *uint, n int) []models.Notification {
	t.Helper()
	out := make([]models.Notification, n)
	for i := range out {
		out[i] = models.Notification{CitizenID: citizenID, Type: models.NotificationReceived, Title: "Thông báo " + itoa(uint(i+1)),
			Body: "Nội dung", CreatedAt: time.Date(2026, 11, 2, 9, i, 0, 0, time.UTC)}
		if i == 0 {
			out[i].ApplicationID = appID
		}
		if err := s.db.Create(&out[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func TestNotificationAPI_ListShapeAndUnreadCount(t *testing.T) {
	s := newAuthServer(t, nil)
	token, id := s.registerAndLogin(t)
	app := testutil.Application(t, s.db, testutil.ServiceType(t, s.db, "KS", testutil.Department(t, s.db, "TP").ID), nil, false)
	rows := seedNotifications(t, s, id, &app.ID, 3)
	s.db.Model(&rows[1]).Update("read_at", time.Now())
	bearer := testutil.WithBearer(token)

	res := testutil.Do(t, s.e, http.MethodGet, notificationsPath+"?size=2", bearer)
	data, _ := res.JSON["data"].([]any)
	meta, _ := res.JSON["meta"].(map[string]any)
	if res.Status != http.StatusOK || len(data) != 2 || meta["total"] != float64(3) || meta["size"] != float64(2) || res.JSON["unread_count"] != float64(2) {
		t.Fatalf("danh sách: %d %s", res.Status, res.Body)
	}
	if first := data[0].(map[string]any); first["title"] != "Thông báo 3" || first["type"] != "received" || first["read_at"] != nil ||
		first["application_id"] != nil || first["application_code"] != nil || first["created_at"] == nil {
		t.Errorf("thông báo mới nhất: %v", first)
	}
	if second := data[1].(map[string]any); second["read_at"] == nil {
		t.Errorf("thông báo đã đọc thiếu read_at: %v", second)
	}

	// unread_only lọc dòng nhưng unread_count vẫn là tổng chưa đọc.
	res = testutil.Do(t, s.e, http.MethodGet, notificationsPath+"?unread_only=true&size=1&page=2", bearer)
	data, _ = res.JSON["data"].([]any)
	meta, _ = res.JSON["meta"].(map[string]any)
	if res.Status != http.StatusOK || len(data) != 1 || meta["total"] != float64(2) || res.JSON["unread_count"] != float64(2) ||
		data[0].(map[string]any)["application_code"] != app.Code {
		t.Errorf("chưa đọc trang 2: %d %s", res.Status, res.Body)
	}
	for _, q := range []string{"?unread_only=maybe", "?page=0", "?size=101"} {
		if res := testutil.Do(t, s.e, http.MethodGet, notificationsPath+q, bearer); res.Status != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s; muốn 422", q, res.Status, res.Body)
		}
	}
}

func TestNotificationAPI_EmptyListIsArray(t *testing.T) {
	s := newAuthServer(t, nil)
	token, _ := s.registerAndLogin(t)
	res := testutil.Do(t, s.e, http.MethodGet, notificationsPath, testutil.WithBearer(token))
	data, ok := res.JSON["data"].([]any)
	if res.Status != http.StatusOK || !ok || len(data) != 0 || res.JSON["unread_count"] != float64(0) {
		t.Errorf("danh sách rỗng: %d %s; muốn data = [] và unread_count 0", res.Status, res.Body)
	}
}

func TestNotificationAPI_MarkReadAndReadAll(t *testing.T) {
	s := newAuthServer(t, nil)
	token, id := s.registerAndLogin(t)
	rows := seedNotifications(t, s, id, nil, 3)
	other := models.Citizen{CitizenIDNumber: "001090000456", PasswordHash: "x", FullName: "Trần Bình", DateOfBirth: time.Date(1991, 3, 4, 0, 0, 0, 0, time.UTC),
		Gender: models.GenderMale, PermanentAddress: "Hà Nội", Phone: "0987654321", Email: "binh@example.com", Status: models.AccountActive}
	s.db.Create(&other)
	theirs := seedNotifications(t, s, other.ID, nil, 1)[0]
	bearer := testutil.WithBearer(token)

	if res := testutil.Do(t, s.e, http.MethodPatch, notificationsPath+"/"+itoa(rows[0].ID)+"/read", bearer); res.Status != http.StatusNoContent {
		t.Fatalf("đánh dấu đã đọc: %d %s", res.Status, res.Body)
	}
	list := testutil.Do(t, s.e, http.MethodGet, notificationsPath, bearer)
	data := list.JSON["data"].([]any)
	if list.JSON["unread_count"] != float64(2) || data[2].(map[string]any)["read_at"] == nil || data[0].(map[string]any)["read_at"] != nil {
		t.Errorf("sau khi đọc một: %s", list.Body)
	}
	for _, path := range []string{"/" + itoa(theirs.ID) + "/read", "/999999/read", "/abc/read", "/0/read"} {
		if res := testutil.Do(t, s.e, http.MethodPatch, notificationsPath+path, bearer); res.Status != http.StatusNotFound {
			t.Errorf("PATCH %s: %d %s; muốn 404", path, res.Status, res.Body)
		}
	}

	if res := testutil.Do(t, s.e, http.MethodPatch, notificationsPath+"/read-all", bearer); res.Status != http.StatusNoContent {
		t.Fatalf("read-all: %d %s", res.Status, res.Body)
	}
	if list = testutil.Do(t, s.e, http.MethodGet, notificationsPath, bearer); list.JSON["unread_count"] != float64(0) {
		t.Errorf("sau read-all: %s", list.Body)
	}
	var untouched models.Notification
	if err := s.db.First(&untouched, theirs.ID).Error; err != nil {
		t.Fatal(err)
	}
	if untouched.ReadAt != nil {
		t.Error("read-all đụng thông báo của công dân khác")
	}
}

func TestNotificationAPI_RequiresCitizenWhoChangedPassword(t *testing.T) {
	s := newAuthServer(t, nil)
	token, id := s.registerAndLogin(t)
	createStaff(t, s.db, "can.bo@dvc.local", models.RoleStaff, nil)
	staffToken := s.staffToken(t, "can.bo@dvc.local")
	routes := []struct{ method, path, body string }{
		{http.MethodGet, notificationsPath, ""},
		{http.MethodPatch, notificationsPath + "/read-all", ""},
		{http.MethodPatch, notificationsPath + "/1/read", ""},
		{http.MethodGet, "/api/me/notification-settings", ""},
		{http.MethodPut, "/api/me/notification-settings", `{"email_enabled":false}`},
	}
	call := func(r struct{ method, path, body string }, bearer string) testutil.Response {
		opts := []testutil.Option{testutil.WithBearer(bearer)}
		if r.body != "" {
			opts = append(opts, testutil.WithJSON(r.body))
		}
		return testutil.Do(t, s.e, r.method, r.path, opts...)
	}
	for _, r := range routes {
		if res := call(r, ""); res.Status != http.StatusUnauthorized {
			t.Errorf("%s %s không token: %d", r.method, r.path, res.Status)
		}
		if res := call(r, staffToken); res.Status != http.StatusUnauthorized {
			t.Errorf("%s %s token cán bộ: %d", r.method, r.path, res.Status)
		}
	}
	s.db.Model(&models.Citizen{ID: id}).Update("must_change_password", true)
	for _, r := range routes {
		if res := call(r, token); res.Status != http.StatusForbidden || errorCode(res) != "password_change_required" {
			t.Errorf("%s %s phải đổi mật khẩu: %d %s", r.method, r.path, res.Status, res.Body)
		}
	}
}
