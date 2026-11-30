package server_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

const chatPath = "/api/admin/chat"

func (a adminAppAPI) send(t *testing.T, method string, who *models.StaffAccount, path, body string) testutil.Response {
	t.Helper()
	return testutil.Do(t, a.e, method, path, testutil.WithBearer(a.token(t, who)), testutil.WithJSON(body))
}

func (a adminAppAPI) openDirect(t *testing.T, who, other *models.StaffAccount, wantStatus int) uint {
	t.Helper()
	res := a.send(t, http.MethodPost, who, chatPath+"/threads/direct", fmt.Sprintf(`{"staff_account_id":%d}`, other.ID))
	if res.Status != wantStatus {
		t.Fatalf("mở direct: %d %s; muốn %d", res.Status, res.Body, wantStatus)
	}
	return uint(res.JSON["id"].(float64))
}

// openAppThread: POST /applications/:id/chat-thread (lấy hoặc tạo thread của hồ sơ).
func (a adminAppAPI) openAppThread(t *testing.T, who *models.StaffAccount, applicationID string) testutil.Response {
	t.Helper()
	return a.send(t, http.MethodPost, who, fmt.Sprintf("%s/%s/chat-thread", adminAppsPath, applicationID), "")
}

func (a adminAppAPI) say(t *testing.T, who *models.StaffAccount, thread uint, body string) testutil.Response {
	t.Helper()
	return a.send(t, http.MethodPost, who, fmt.Sprintf("%s/threads/%d/messages", chatPath, thread), body)
}

func jsonBody(s string) string {
	b, _ := json.Marshal(map[string]string{"body": s})
	return string(b)
}

func (a adminAppAPI) unread(t *testing.T, who *models.StaffAccount) int {
	t.Helper()
	res := a.get(t, who, chatPath+"/unread-count")
	if res.Status != http.StatusOK {
		t.Fatalf("unread-count: %d %s", res.Status, res.Body)
	}
	return int(res.JSON["total"].(float64))
}

func TestChatAPI_DirectFlowUnreadAndRead(t *testing.T) {
	a := newAdminAppAPI(t)
	thread := a.openDirect(t, a.StaffA1, a.StaffB, http.StatusCreated)
	if again := a.openDirect(t, a.StaffB, a.StaffA1, http.StatusOK); again != thread {
		t.Fatalf("mở lại từ phía kia ra thread %d; muốn %d", again, thread)
	}
	res := a.say(t, a.StaffA1, thread, jsonBody("  chào bạn  "))
	if res.Status != http.StatusCreated || res.JSON["body"] != "chào bạn" || res.JSON["sender_id"] != float64(a.StaffA1.ID) ||
		res.JSON["thread_id"] != float64(thread) || res.JSON["sender_name"] != a.StaffA1.FullName {
		t.Fatalf("gửi: %d %s", res.Status, res.Body)
	}
	last := res.JSON["id"].(float64)
	a.say(t, a.StaffA1, thread, jsonBody("bạn có đó không"))

	if got := a.unread(t, a.StaffB); got != 2 {
		t.Errorf("unread của người nhận = %d; muốn 2", got)
	}
	if got := a.unread(t, a.StaffA1); got != 0 {
		t.Errorf("unread của người gửi = %d; muốn 0", got)
	}
	list := a.get(t, a.StaffB, chatPath+"/threads")
	row := list.JSON["data"].([]any)[0].(map[string]any)
	peer := row["peer"].(map[string]any)
	if list.Status != http.StatusOK || row["id"] != float64(thread) || row["kind"] != "direct" || row["unread_count"] != float64(2) ||
		peer["id"] != float64(a.StaffA1.ID) || row["application_id"] != nil ||
		row["last_message"].(map[string]any)["body"] != "bạn có đó không" {
		t.Errorf("list: %d %s", list.Status, list.Body)
	}
	msgs := a.get(t, a.StaffB, fmt.Sprintf("%s/threads/%d/messages", chatPath, thread))
	if data := msgs.JSON["data"].([]any); msgs.Status != http.StatusOK || len(data) != 2 || msgs.JSON["has_more"] != false ||
		data[1].(map[string]any)["id"] != last {
		t.Errorf("messages: %d %s", msgs.Status, msgs.Body)
	}

	readPath := fmt.Sprintf("%s/threads/%d/read", chatPath, thread)
	if res := a.send(t, http.MethodPut, a.StaffB, readPath, `{"last_read_message_id":`+strconv.Itoa(int(last))+`}`); res.Status != http.StatusNoContent {
		t.Fatalf("read: %d %s", res.Status, res.Body)
	}
	if got := a.unread(t, a.StaffB); got != 1 {
		t.Errorf("unread sau khi đọc tin đầu = %d; muốn 1", got)
	}
	// Mốc lùi hoặc id bịa không làm đổi kết quả sai.
	a.send(t, http.MethodPut, a.StaffB, readPath, `{"last_read_message_id":1}`)
	if got := a.unread(t, a.StaffB); got != 1 {
		t.Errorf("unread sau khi gửi mốc lùi = %d; muốn vẫn 1", got)
	}
	a.send(t, http.MethodPut, a.StaffB, readPath, `{"last_read_message_id":999999}`)
	if got := a.unread(t, a.StaffB); got != 0 {
		t.Errorf("unread sau khi đọc hết = %d; muốn 0", got)
	}
}

func TestChatAPI_ApplicationThread(t *testing.T) {
	a := newAdminAppAPI(t)
	id := fmt.Sprint(a.A1.ID)
	res := a.openAppThread(t, a.StaffA1, id)
	if res.Status != http.StatusCreated || res.JSON["kind"] != "application" || res.JSON["application_code"] != a.A1.Code ||
		res.JSON["peer"] != nil {
		t.Fatalf("mở lần 1: %d %s", res.Status, res.Body)
	}
	thread := uint(res.JSON["id"].(float64))
	if again := a.openAppThread(t, a.MgrA, id); again.Status != http.StatusOK || again.JSON["id"] != res.JSON["id"] {
		t.Errorf("manager mở lại: %d %s", again.Status, again.Body)
	}
	if r := a.say(t, a.StaffA1, thread, jsonBody("em cần hỗ trợ")); r.Status != http.StatusCreated {
		t.Fatalf("gửi: %d %s", r.Status, r.Body)
	}
	if got := a.unread(t, a.MgrA); got != 1 { // MgrA đã mở thread nên là participant
		t.Errorf("unread của manager = %d; muốn 1", got)
	}
	// Super admin chưa mở thì chưa là participant: không có unread dù thấy được hồ sơ.
	if got := a.unread(t, a.Super); got != 0 {
		t.Errorf("unread của super admin = %d; muốn 0", got)
	}
}

// GET không còn là đường mở thread: không tạo thread, không thêm participant (405 từ router Echo).
func TestChatAPI_ApplicationThreadGetCreatesNothing(t *testing.T) {
	a := newAdminAppAPI(t)
	res := a.get(t, a.StaffA1, fmt.Sprintf("%s/%d/chat-thread", adminAppsPath, a.A1.ID))
	if res.Status != http.StatusMethodNotAllowed {
		t.Errorf("GET chat-thread: %d %s; muốn 405", res.Status, res.Body)
	}
	for name, table := range map[string]any{"chat_threads": &models.ChatThread{}, "chat_participants": &models.ChatParticipant{}} {
		var n int64
		testutil.RequireOK(t, a.db.Model(table).Count(&n))
		if n != 0 {
			t.Errorf("%s có %d dòng sau GET; muốn 0", name, n)
		}
	}
}

func TestChatAPI_ContactsExcludeSelfAndFilter(t *testing.T) {
	a := newAdminAppAPI(t)
	res := a.get(t, a.StaffA1, chatPath+"/contacts")
	data := res.JSON["data"].([]any)
	if res.Status != http.StatusOK || len(data) != 5 {
		t.Fatalf("contacts: %d %s; muốn 5 người (mọi role trừ mình)", res.Status, res.Body)
	}
	for _, d := range data {
		if d.(map[string]any)["id"] == float64(a.StaffA1.ID) {
			t.Error("danh bạ chứa chính mình")
		}
	}
	res = a.get(t, a.StaffA1, chatPath+"/contacts?q=mgr-none")
	if data := res.JSON["data"].([]any); len(data) != 1 || data[0].(map[string]any)["role"] != "manager" ||
		data[0].(map[string]any)["department_name"] != nil {
		t.Errorf("tìm manager chưa có phòng: %s", res.Body)
	}
}

func TestChatAPI_RequiresStaffWhoChangedPassword(t *testing.T) {
	a := newAdminAppAPI(t)
	if r := testutil.Do(t, a.e, http.MethodGet, chatPath+"/threads"); r.Status != http.StatusUnauthorized {
		t.Errorf("không token: %d; muốn 401", r.Status)
	}
	testutil.RequireOK(t, a.db.Model(a.StaffA1).Update("must_change_password", true))
	tok := a.staffToken(t, a.StaffA1.Email)
	if r := testutil.Do(t, a.e, http.MethodGet, chatPath+"/threads", testutil.WithBearer(tok)); r.Status != http.StatusForbidden {
		t.Errorf("phải đổi mật khẩu: %d; muốn 403", r.Status)
	}
}
