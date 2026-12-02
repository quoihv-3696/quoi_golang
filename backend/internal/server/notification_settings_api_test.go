package server_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

const settingsPath = "/api/me/notification-settings"

func TestNotificationSettingsAPI_RoundTripAndValidation(t *testing.T) {
	s := newAuthServer(t, nil)
	token, id := s.registerAndLogin(t)
	bearer := testutil.WithBearer(token)
	put := func(body string) testutil.Response {
		return testutil.Do(t, s.e, http.MethodPut, settingsPath, bearer, testutil.WithJSON(body))
	}

	if res := testutil.Do(t, s.e, http.MethodGet, settingsPath, bearer); res.Status != http.StatusOK || res.JSON["email_enabled"] != true {
		t.Fatalf("mặc định: %d %s; muốn email_enabled = true", res.Status, res.Body)
	}
	var before models.Citizen
	s.db.First(&before, id)
	if res := put(`{"email_enabled":false}`); res.Status != http.StatusOK || res.JSON["email_enabled"] != false {
		t.Fatalf("tắt: %d %s", res.Status, res.Body)
	}
	if res := testutil.Do(t, s.e, http.MethodGet, settingsPath, bearer); res.JSON["email_enabled"] != false {
		t.Errorf("đọc lại sau khi tắt: %s", res.Body)
	}
	var after models.Citizen
	s.db.First(&after, id)
	if !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Errorf("updated_at đổi %v -> %v; muốn giữ để form hồ sơ không bị 409 giả", before.UpdatedAt, after.UpdatedAt)
	}
	if res := put(`{"email_enabled":true}`); res.Status != http.StatusOK || res.JSON["email_enabled"] != true {
		t.Errorf("bật lại: %d %s", res.Status, res.Body)
	}
	// Gửi lại đúng giá trị đang có (double-click, retry): vẫn 200 nhưng không có gì đổi nên không ghi log.
	if res := put(`{"email_enabled":true}`); res.Status != http.StatusOK || res.JSON["email_enabled"] != true {
		t.Errorf("gửi lại giá trị đang có: %d %s", res.Status, res.Body)
	}
	var logs int64
	s.db.Model(&models.ActivityLog{}).Where("action = ?", models.ActionCitizenNotifySettings).Count(&logs)
	if logs != 2 {
		t.Errorf("%d dòng log đổi cài đặt; muốn 2 (gửi lại giá trị đang có không ghi)", logs)
	}

	for name, body := range map[string]string{"thiếu": `{}`, "null": `{"email_enabled":null}`} {
		res := put(body)
		fields, _ := res.JSON["error"].(map[string]any)["fields"].(map[string]any)
		if res.Status != http.StatusUnprocessableEntity || fields["email_enabled"] == nil {
			t.Errorf("%s: %d %s; muốn 422 ở email_enabled", name, res.Status, res.Body)
		}
	}
	// Sai kiểu không đọc được vào DTO: binder trả 400 như mọi API JSON khác.
	if res := put(`{"email_enabled":"yes"}`); res.Status != http.StatusBadRequest {
		t.Errorf("sai kiểu: %d %s; muốn 400", res.Status, res.Body)
	}
	if res := put(`not json`); res.Status != http.StatusBadRequest {
		t.Errorf("không phải JSON: %d %s; muốn 400", res.Status, res.Body)
	}
}

// Tắt email rồi nộp hồ sơ: thông báo "received" vẫn có trên trang nhưng event không yêu cầu gửi email; bật lại thì event yêu cầu gửi.
func TestNotificationSettingsAPI_EmailOffSuppressesEmailButKeepsNotification(t *testing.T) {
	a := newSubmitAPI(t, 1<<20)
	bearer := testutil.WithBearer(a.token)
	setEmail := func(body string) {
		t.Helper()
		if res := testutil.Do(t, a.e, http.MethodPut, settingsPath, bearer, testutil.WithJSON(body)); res.Status != http.StatusOK {
			t.Fatalf("đổi cài đặt: %d %s", res.Status, res.Body)
		}
	}

	setEmail(`{"email_enabled":false}`)
	if res := a.post(t, a.values(apiFormData), twoFiles()...); res.Status != http.StatusCreated {
		t.Fatalf("nộp hồ sơ: %d %s", res.Status, res.Body)
	}
	if blocks := a.emailEvents(t); len(blocks) != 1 || blocks[0].Email == nil || blocks[0].Email.Deliver {
		t.Fatalf("tắt email mà event vẫn yêu cầu gửi: %+v", blocks)
	}
	list := testutil.Do(t, a.e, http.MethodGet, notificationsPath, bearer)
	data, _ := list.JSON["data"].([]any)
	if list.Status != http.StatusOK || len(data) != 1 || list.JSON["unread_count"] != float64(1) {
		t.Fatalf("danh sách thông báo: %d %s; muốn 1 thông báo chưa đọc", list.Status, list.Body)
	}
	first := data[0].(map[string]any)
	if code, _ := first["application_code"].(string); first["type"] != "received" || !strings.HasPrefix(code, "HS-") || first["application_id"] == nil {
		t.Errorf("thông báo = %v; muốn received gắn hồ sơ", first)
	}
	var n models.Notification
	a.db.First(&n)
	if n.EmailedAt != nil {
		t.Errorf("emailed_at = %v; muốn nil khi tắt email", n.EmailedAt)
	}

	setEmail(`{"email_enabled":true}`)
	if res := a.post(t, a.values(apiFormData), twoFiles()...); res.Status != http.StatusCreated {
		t.Fatalf("nộp hồ sơ lần 2: %d %s", res.Status, res.Body)
	}
	if blocks := a.emailEvents(t); len(blocks) != 2 || blocks[1].Email == nil || !blocks[1].Email.Deliver || blocks[1].Email.To != "an@example.com" {
		t.Errorf("bật email: %+v; muốn event thứ 2 deliver = true tới an@example.com", blocks)
	}
}
