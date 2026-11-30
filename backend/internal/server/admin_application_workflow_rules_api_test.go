package server_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestAdminApplicationWorkflowAPI_PermissionsAndStatuses(t *testing.T) {
	a := newWorkflowAPI(t)
	cases := []struct {
		name   string
		who    *models.StaffAccount
		action string
		body   string
		status int
	}{
		{"staff duyệt", a.staffA, "/approve", `{}`, http.StatusForbidden},
		{"từ chối không lý do", a.staffA, "/reject", `{"reason":"  "}`, http.StatusUnprocessableEntity},
		{"yêu cầu bổ sung không ghi chú", a.staffA, "/request-supplement", `{}`, http.StatusUnprocessableEntity},
		{"người không giữ từ chối", a.mgrA, "/reject", `{"reason":"x"}`, http.StatusForbidden},
		{"người không giữ trả kết quả", a.mgrA, "/return-result", `{}`, http.StatusForbidden},
		{"chưa có quyết định mà trả kết quả", a.staffA, "/return-result", `{}`, http.StatusConflict},
		{"ngoài phạm vi", a.staffB, "/reject", `{"reason":"x"}`, http.StatusNotFound},
		{"body hỏng", a.staffA, "/reject", `{`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		if res := a.act(t, tc.who, tc.action, tc.body); res.Status != tc.status {
			t.Errorf("%s: %d %s; muốn %d", tc.name, res.Status, res.Body, tc.status)
		}
	}
	if res := a.act(t, a.staffA, "/reject", `{"reason":""}`); res.JSON["error"].(map[string]any)["fields"].(map[string]any)["reason"] == nil {
		t.Errorf("422 thiếu fields.reason: %s", res.Body)
	}
	// Không có hồ sơ / id sai.
	res := testutil.Do(t, a.e, http.MethodPost, adminAppsPath+"/999999/approve", testutil.WithBearer(a.tokenOf(t, a.super)), testutil.WithJSON(`{}`))
	if res.Status != http.StatusNotFound {
		t.Errorf("hồ sơ không có: %d", res.Status)
	}
	if got := a.detail(t, a.staffA); got.JSON["status"] != "received" {
		t.Errorf("các lỗi trên làm đổi hồ sơ: %s", got.Body)
	}
}

func TestAdminApplicationWorkflowAPI_ManagerAndRejectPaths(t *testing.T) {
	a := newWorkflowAPI(t)
	// Manager phòng của hồ sơ (không giữ) chuyển được; người nhận giữ thì manager phòng người giữ cũng chuyển được.
	a.must(t, a.mgrA, "/forward", a.forwardBody(a.staffB, ""), http.StatusOK)
	if d := a.detail(t, a.mgrB); !strings.Contains(strings.Join(allowed(d), ","), "forward") {
		t.Errorf("manager phòng người giữ không thấy forward: %v", allowed(d))
	}
	a.must(t, a.mgrB, "/forward", a.forwardBody(a.mgrB, ""), http.StatusUnprocessableEntity) // tự chuyển cho mình
	a.must(t, a.mgrB, "/forward", a.forwardBody(a.mgrA, "về phòng A"), http.StatusOK)

	// Approve ở received khi người giữ là manager.
	a.must(t, a.mgrA, "/approve", `{}`, http.StatusOK)
}

// Công dân không bổ sung: người giữ từ chối được ngay ở "Yêu cầu bổ sung".
func TestAdminApplicationWorkflowAPI_RejectWhileSupplementRequired(t *testing.T) {
	a := newWorkflowAPI(t)
	a.setApp(t, map[string]any{"status": models.StatusSupplementRequired})
	res := a.must(t, a.staffA, "/reject", `{"reason":"Công dân không bổ sung"}`, http.StatusOK)
	if res.JSON["status"] != "rejected" || res.JSON["rejection_reason"] != "Công dân không bổ sung" {
		t.Errorf("reject: %s", res.Body)
	}
}

func TestAdminApplicationWorkflowAPI_ForwardRecipientValidation(t *testing.T) {
	a := newWorkflowAPI(t)
	noDept := testutil.Staff(t, a.db, "nodept@dvc.local", models.RoleStaff, nil)
	locked := testutil.Staff(t, a.db, "locked@dvc.local", models.RoleStaff, &a.deptB.ID)
	gone := testutil.Staff(t, a.db, "gone@dvc.local", models.RoleStaff, &a.deptB.ID)
	testutil.RequireOK(t, a.db.Model(locked).Update("status", models.AccountLocked))
	testutil.RequireOK(t, a.db.Delete(gone))
	for name, body := range map[string]string{
		"không chọn": `{"message":"x"}`, "chính mình": a.forwardBody(a.staffA, ""), "super admin": a.forwardBody(a.super, ""),
		"chưa có phòng": a.forwardBody(noDept, ""), "bị khóa": a.forwardBody(locked, ""), "đã xóa": a.forwardBody(gone, ""),
		"không có": `{"to_staff_account_id":999999}`,
	} {
		res := a.act(t, a.staffA, "/forward", body)
		fields, _ := res.JSON["error"].(map[string]any)["fields"].(map[string]any)
		if res.Status != http.StatusUnprocessableEntity || fields["to_staff_account_id"] == nil {
			t.Errorf("%s: %d %s", name, res.Status, res.Body)
		}
	}
	// Người nhận hợp lệ nhưng message quá dài: 422 ở message.
	res := a.act(t, a.staffA, "/forward", a.forwardBody(a.staffB, strings.Repeat("x", 2001)))
	if fields, _ := res.JSON["error"].(map[string]any)["fields"].(map[string]any); res.Status != http.StatusUnprocessableEntity || fields["message"] == nil {
		t.Errorf("message dài: %d %s", res.Status, res.Body)
	}
}

// Công dân tắt email: từ chối vẫn tạo thông báo, khối email của event deliver = false.
func TestAdminApplicationWorkflowAPI_EmailOffStillNotifies(t *testing.T) {
	a := newWorkflowAPI(t)
	testutil.RequireOK(t, a.db.Model(&models.Citizen{}).Where("id = ?", a.citizen).Update("email_notifications", false))
	a.must(t, a.staffA, "/reject", `{"reason":"Không đủ điều kiện"}`, http.StatusOK)
	var n int64
	a.db.Model(&models.Notification{}).Where("application_id = ? AND type = ?", a.appID, models.NotificationRejected).Count(&n)
	blocks := a.emailEvents(t)
	if last := blocks[len(blocks)-1]; last.Email == nil || last.Email.Deliver || n != 1 {
		t.Errorf("event cuối = %+v, %d thông báo từ chối; muốn deliver = false và 1 thông báo", last, n)
	}
}

func TestAdminApplicationWorkflowAPI_ForwardRecipientsList(t *testing.T) {
	a := newWorkflowAPI(t)
	testutil.Staff(t, a.db, "nodept@dvc.local", models.RoleStaff, nil)
	for _, who := range []*models.StaffAccount{a.staffA, a.mgrA, a.super} { // mọi role cán bộ gọi được
		res := testutil.Do(t, a.e, http.MethodGet, adminAppsPath+"/forward-recipients", testutil.WithBearer(a.tokenOf(t, who)))
		if res.Status != http.StatusOK {
			t.Fatalf("%s: %d %s", who.Email, res.Status, res.Body)
		}
		data := res.JSON["data"].([]any)
		for _, row := range data {
			m := row.(map[string]any)
			if m["id"] == float64(who.ID) || m["role"] == "super_admin" || m["department"].(map[string]any)["name"] == "" ||
				m["email"] != nil || m["phone"] != nil {
				t.Errorf("%s thấy dòng sai: %v", who.Email, m)
			}
		}
		if who == a.staffA {
			// Theo tên phòng ("Phòng B" trước "Phòng TP"), manager trước.
			ids := []float64{data[0].(map[string]any)["id"].(float64), data[1].(map[string]any)["id"].(float64), data[2].(map[string]any)["id"].(float64)}
			if len(data) != 3 || ids[0] != float64(a.mgrB.ID) || ids[1] != float64(a.staffB.ID) || ids[2] != float64(a.mgrA.ID) {
				t.Errorf("danh sách của staffA = %v", data)
			}
		}
	}
	if res := testutil.Do(t, a.e, http.MethodGet, adminAppsPath+"/forward-recipients"); res.Status != http.StatusUnauthorized {
		t.Errorf("không token: %d", res.Status)
	}
}
