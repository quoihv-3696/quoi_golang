package server_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Luồng demo phase 16: staff phòng A chuyển staff phòng B → chuyển trưởng phòng B → trưởng phòng duyệt → chuyển lại staff B
// → staff B tải tài liệu phản hồi và trả kết quả. Kiểm trạng thái, lịch sử, thông báo, email, activity log, chi tiết của
// công dân.
func TestAdminApplicationWorkflowAPI_FullFlow(t *testing.T) {
	a := newWorkflowAPI(t)

	// 1. staffA chuyển staffB: received → processing, người nhận thấy hồ sơ mới.
	if a.unseen(t, a.staffB) != 0 {
		t.Fatal("staffB đã có hồ sơ mới từ trước")
	}
	res := a.must(t, a.staffA, "/forward", a.forwardBody(a.staffB, "Nhờ phòng B xác minh"), http.StatusOK)
	if res.JSON["status"] != "processing" || res.JSON["assignee"].(map[string]any)["id"] != float64(a.staffB.ID) ||
		res.JSON["is_new"] != false {
		t.Errorf("forward 1: %s", res.Body)
	}
	if a.unseen(t, a.staffB) != 1 || a.unseen(t, a.staffA) != 0 {
		t.Error("unseen-count sau khi chuyển: staffB phải là 1, staffA 0")
	}
	if d := a.detail(t, a.staffB); d.JSON["is_new"] != true || strings.Join(allowed(d), ",") != "forward,request_supplement,reject,upload_response" {
		t.Errorf("staffB thấy: is_new %v, allowed %v", d.JSON["is_new"], allowed(d))
	}

	// 1b. staffB tải tài liệu phản hồi (chỉ được trước khi duyệt / từ chối).
	up := testutil.Do(t, a.e, http.MethodPost, a.appURL("/documents"), testutil.WithBearer(a.tokenOf(t, a.staffB)),
		testutil.WithMultipart(t, map[string]string{"note": "Giấy phép"}, testutil.MultipartFile{Field: "file_1", FileName: "giay-phep.pdf", Content: testutil.PDF(90)}))
	if up.Status != http.StatusOK {
		t.Fatalf("upload: %d %s", up.Status, up.Body)
	}

	// 2. staffB chuyển trưởng phòng B; 3. trưởng phòng duyệt.
	a.must(t, a.staffB, "/forward", a.forwardBody(a.mgrB, ""), http.StatusOK)
	// Email kết quả lỗi nên hồ sơ không tự trả: luồng này đi tiếp bằng nút "Trả kết quả" dự phòng (tự trả có test riêng).
	a.emails.Wait()
	a.mail.Err = errors.New("smtp tắt")
	res = a.must(t, a.mgrB, "/approve", `{"note":"Nhận kết quả tại quầy"}`, http.StatusOK)
	if res.JSON["status"] != "approved" || res.JSON["result_note"] != "Nhận kết quả tại quầy" || res.JSON["decided_at"] == nil ||
		strings.Join(allowed(res), ",") != "forward,return_result" {
		t.Errorf("approve: %s", res.Body)
	}

	// 4. trưởng phòng chuyển staffB (hồ sơ đã duyệt giữ nguyên trạng thái); 5. staffB trả kết quả. Tải tài liệu sau duyệt bị chặn.
	res = a.must(t, a.mgrB, "/forward", a.forwardBody(a.staffB, "Trả kết quả giúp"), http.StatusOK)
	if res.JSON["status"] != "approved" {
		t.Errorf("forward sau duyệt: %s", res.Body)
	}
	late := testutil.Do(t, a.e, http.MethodPost, a.appURL("/documents"), testutil.WithBearer(a.tokenOf(t, a.staffB)),
		testutil.WithMultipart(t, map[string]string{"note": "Muộn"}, testutil.MultipartFile{Field: "file_1", FileName: "muon.pdf", Content: testutil.PDF(90)}))
	if late.Status != http.StatusConflict {
		t.Errorf("upload sau duyệt: %d %s; muốn 409", late.Status, late.Body)
	}
	res = a.must(t, a.staffB, "/return-result", `{"note":"Đã trả bản giấy"}`, http.StatusOK)
	if res.JSON["returned_at"] == nil || len(allowed(res)) != 0 {
		t.Errorf("return-result: %s", res.Body)
	}
	// Sau khi đóng: mọi thao tác 409.
	a.must(t, a.staffB, "/return-result", `{}`, http.StatusConflict)
	a.must(t, a.super, "/forward", a.forwardBody(a.staffA, ""), http.StatusConflict)

	a.checkFlowRecords(t)
}

func (a workflowAPI) checkFlowRecords(t *testing.T) {
	t.Helper()
	var hs []models.ApplicationHistory
	testutil.RequireOK(t, a.db.Where("application_id = ?", a.appID).Order("id").Find(&hs))
	want := []struct {
		actor     *models.StaffAccount
		action    models.HistoryAction
		recipient *models.StaffAccount
		from, to  models.StatusCode
		note      string
	}{
		{nil, models.ActionSubmit, a.staffA, "", models.StatusReceived, ""},
		{a.staffA, models.ActionForward, a.staffB, models.StatusReceived, models.StatusProcessing, "Nhờ phòng B xác minh"},
		{a.staffB, models.ActionUploadResponse, nil, "", "", "Giấy phép"},
		{a.staffB, models.ActionForward, a.mgrB, "", "", ""},
		{a.mgrB, models.ActionApprove, nil, models.StatusProcessing, models.StatusApproved, "Nhận kết quả tại quầy"},
		{a.mgrB, models.ActionForward, a.staffB, "", "", "Trả kết quả giúp"},
		{a.staffB, models.ActionReturnResult, nil, "", "", "Đã trả bản giấy"},
	}
	if len(hs) != len(want) {
		t.Fatalf("%d dòng history; muốn %d: %+v", len(hs), len(want), hs)
	}
	id := func(s *models.StaffAccount) uint {
		if s == nil {
			return 0
		}
		return s.ID
	}
	val := func(p *uint) uint {
		if p == nil {
			return 0
		}
		return *p
	}
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	status := func(p *models.StatusCode) models.StatusCode {
		if p == nil {
			return ""
		}
		return *p
	}
	for i, w := range want {
		h := hs[i]
		if h.Action != w.action || val(h.StaffAccountID) != id(w.actor) || val(h.RecipientID) != id(w.recipient) ||
			status(h.FromStatus) != w.from || status(h.ToStatus) != w.to || str(h.Note) != w.note {
			t.Errorf("history %d = %+v; muốn %+v", i, h, w)
		}
	}

	var ns []models.Notification
	testutil.RequireOK(t, a.db.Where("application_id = ?", a.appID).Order("id").Find(&ns))
	if len(ns) != 2 || ns[0].Type != models.NotificationReceived || ns[1].Type != models.NotificationApproved ||
		!strings.Contains(ns[1].Body, "Nhận kết quả tại quầy") {
		t.Errorf("notifications = %+v", ns)
	}
	a.emails.Wait()
	if sent := a.mail.Sent(); len(sent) != 1 || ns[1].EmailedAt != nil { // chỉ email xác nhận; email duyệt bị lỗi
		t.Errorf("emails = %+v, notification duyệt %+v", sent, ns[1])
	}

	var logs []models.ActivityLog
	testutil.RequireOK(t, a.db.Where("action LIKE 'application.%' AND action <> ?", models.ActionApplicationSubmit).Order("id").Find(&logs))
	wantActions := []string{"application.forward", "application.upload_response", "application.forward", "application.approve",
		"application.forward", "application.return_result"}
	if len(logs) != len(wantActions) {
		t.Fatalf("%d activity log; muốn %d", len(logs), len(wantActions))
	}
	for i, l := range logs {
		if l.Action != wantActions[i] || !strings.Contains(l.Description, a.code) ||
			strings.Contains(l.Description, "tại quầy") || strings.Contains(l.Description, "xác minh") {
			t.Errorf("log %d = %s %q", i, l.Action, l.Description)
		}
	}

	// Công dân thấy trạng thái, kết quả và tài liệu phản hồi.
	res := testutil.Do(t, a.e, http.MethodGet, myAppsPath+"/"+a.code, testutil.WithBearer(a.token))
	if res.Status != http.StatusOK || res.JSON["status"] != "approved" || res.JSON["returned_at"] == nil ||
		res.JSON["result_note"] != "Nhận kết quả tại quầy" || !strings.Contains(res.Body, `"kind":"response"`) {
		t.Errorf("công dân thấy: %d %s", res.Status, res.Body)
	}
}
