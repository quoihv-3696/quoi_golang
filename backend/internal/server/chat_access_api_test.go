package server_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Ngoài phạm vi, người thứ ba và hồ sơ xóa mềm đều 404 cho mở / đọc / gửi / đánh dấu đọc.
func TestChatAPI_AccessIsNotFound(t *testing.T) {
	a := newAdminAppAPI(t)
	direct := a.openDirect(t, a.StaffA1, a.StaffB, http.StatusCreated)
	a.say(t, a.StaffA1, direct, jsonBody("riêng tư"))
	appThread := uint(a.get(t, a.StaffA1, fmt.Sprintf("%s/%d/chat-thread", adminAppsPath, a.A1.ID)).JSON["id"].(float64))
	a.say(t, a.StaffA1, appThread, jsonBody("về hồ sơ A1"))

	// Hồ sơ A2 có thread (super admin mở) rồi bị xóa mềm.
	deletedThread := uint(a.get(t, a.Super, fmt.Sprintf("%s/%d/chat-thread", adminAppsPath, a.A2.ID)).JSON["id"].(float64))
	testutil.RequireOK(t, a.db.Delete(a.A2))

	for _, tc := range []struct {
		name   string
		who    *models.StaffAccount
		thread uint
	}{
		{"người thứ ba với direct", a.StaffA2, direct},
		{"staff ngoài phạm vi với thread hồ sơ", a.StaffA2, appThread},
		{"hồ sơ xóa mềm", a.Super, deletedThread},
		{"thread không tồn tại", a.Super, 987654},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := fmt.Sprintf("%s/threads/%d", chatPath, tc.thread)
			for _, r := range []testutil.Response{
				a.get(t, tc.who, base+"/messages"),
				a.say(t, tc.who, tc.thread, jsonBody("lén")),
				a.send(t, http.MethodPut, tc.who, base+"/read", `{"last_read_message_id":1}`),
			} {
				if r.Status != http.StatusNotFound {
					t.Errorf("%d %s; muốn 404", r.Status, r.Body)
				}
			}
		})
	}
	if r := a.get(t, a.StaffA2, fmt.Sprintf("%s/%d/chat-thread", adminAppsPath, a.A1.ID)); r.Status != http.StatusNotFound {
		t.Errorf("mở thread hồ sơ ngoài phạm vi: %d; muốn 404", r.Status)
	}
	for _, id := range []string{fmt.Sprint(a.A2.ID), "987654", "abc"} { // đã xóa, không có, sai định dạng
		if r := a.get(t, a.Super, fmt.Sprintf("%s/%s/chat-thread", adminAppsPath, id)); r.Status != http.StatusNotFound {
			t.Errorf("mở thread hồ sơ %s: %d; muốn 404", id, r.Status)
		}
	}
	// Thread hồ sơ đã xóa mềm không còn trong list / unread của người từng tham gia.
	if list := a.get(t, a.Super, chatPath+"/threads"); len(list.JSON["data"].([]any)) != 0 {
		t.Errorf("list của super admin: %s; muốn rỗng (thread chưa có tin / hồ sơ đã xóa)", list.Body)
	}
	// Direct của A1–B không rò sang người khác; thread hồ sơ A1 vẫn đọc được với người có quyền.
	if r := a.get(t, a.MgrA, fmt.Sprintf("%s/threads/%d/messages", chatPath, appThread)); r.Status != http.StatusOK {
		t.Errorf("manager phòng A đọc thread hồ sơ: %d %s", r.Status, r.Body)
	}
	if r := a.send(t, http.MethodPost, a.StaffA1, chatPath+"/threads/direct", `{"staff_account_id":987654}`); r.Status != http.StatusNotFound {
		t.Errorf("mở direct với cán bộ không có: %d; muốn 404", r.Status)
	}
}

func TestChatAPI_ValidationErrors(t *testing.T) {
	a := newAdminAppAPI(t)
	thread := a.openDirect(t, a.StaffA1, a.StaffB, http.StatusCreated)
	for name, body := range map[string]string{
		"rỗng":                   jsonBody(""),
		"chỉ khoảng trắng":       jsonBody(" \n\t "),
		"thiếu body":             `{}`,
		"2001 ký tự":             jsonBody(strings.Repeat("a", 2001)),
		"2001 emoji > 8000 byte": jsonBody(strings.Repeat("😀", 2001)),
		"bidi RLO":               jsonBody("hello \u202e dlrow"),
		"NUL":                    `{"body":"a\u0000b"}`,
		"ký tự điều khiển":       `{"body":"a\u0007b"}`,
	} {
		t.Run(name, func(t *testing.T) {
			res := a.say(t, a.StaffA1, thread, body)
			fields, _ := res.JSON["error"].(map[string]any)["fields"].(map[string]any)
			if res.Status != http.StatusUnprocessableEntity || fields["body"] == nil {
				t.Errorf("%d %s; muốn 422 ở ô body", res.Status, res.Body)
			}
		})
	}
	if res := a.say(t, a.StaffA1, thread, jsonBody(strings.Repeat("😀", 2000)+"\n")); res.Status != http.StatusCreated {
		t.Errorf("2000 emoji (8000 byte) + xuống dòng cuối: %d %s; muốn 201", res.Status, res.Body)
	}
	if res := a.say(t, a.StaffA1, thread, jsonBody("dòng 1\ndòng 2\tđuôi")); res.Status != http.StatusCreated {
		t.Errorf("xuống dòng / tab hợp lệ: %d %s", res.Status, res.Body)
	}
	base := fmt.Sprintf("%s/threads/%d", chatPath, thread)
	for name, r := range map[string]testutil.Response{
		"mở với chính mình":  a.send(t, http.MethodPost, a.StaffA1, chatPath+"/threads/direct", fmt.Sprintf(`{"staff_account_id":%d}`, a.StaffA1.ID)),
		"mở thiếu id":        a.send(t, http.MethodPost, a.StaffA1, chatPath+"/threads/direct", `{}`),
		"read thiếu mốc":     a.send(t, http.MethodPut, a.StaffA1, base+"/read", `{}`),
		"read mốc 0":         a.send(t, http.MethodPut, a.StaffA1, base+"/read", `{"last_read_message_id":0}`),
		"limit 0":            a.get(t, a.StaffA1, base+"/messages?limit=0"),
		"limit 101":          a.get(t, a.StaffA1, base+"/messages?limit=101"),
		"before_id sai":      a.get(t, a.StaffA1, base+"/messages?before_id=abc"),
		"size trang quá lớn": a.get(t, a.StaffA1, chatPath+"/threads?size=101"),
		"danh bạ có NUL":     a.get(t, a.StaffA1, chatPath+"/contacts?q=a%00b"),
		"danh bạ q quá dài":  a.get(t, a.StaffA1, chatPath+"/contacts?q="+strings.Repeat("a", 300)),
	} {
		if r.Status != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s; muốn 422", name, r.Status, r.Body)
		}
	}
}
