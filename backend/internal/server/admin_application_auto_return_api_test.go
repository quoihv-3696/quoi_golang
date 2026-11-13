package server_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Email kết quả gửi xong → hồ sơ tự trả: công dân thấy returned_at, chi tiết của cán bộ không còn action, nút tay 409.
func TestAdminApplicationAutoReturnAPI_EmailDeliveredReturnsApplication(t *testing.T) {
	a := newWorkflowAPI(t)
	a.setApp(t, map[string]any{"assignee_id": a.mgrA.ID})
	a.must(t, a.mgrA, "/approve", `{"note":"Nhận tại quầy"}`, http.StatusOK)
	a.emails.Wait()

	res := testutil.Do(t, a.e, http.MethodGet, myAppsPath+"/"+a.code, testutil.WithBearer(a.token))
	if res.Status != http.StatusOK || res.JSON["status"] != "approved" || res.JSON["returned_at"] == nil {
		t.Errorf("công dân thấy: %d %s", res.Status, res.Body)
	}
	if allowedActions := allowed(a.detail(t, a.mgrA)); len(allowedActions) != 0 {
		t.Errorf("allowed_actions = %v, muốn rỗng", allowedActions)
	}
	var h models.ApplicationHistory
	testutil.RequireOK(t, a.db.Where("application_id = ? AND action = ?", a.appID, models.ActionReturnResult).Take(&h))
	if h.StaffAccountID == nil || *h.StaffAccountID != a.mgrA.ID || h.Note == nil || !strings.Contains(*h.Note, "Tự động") {
		t.Errorf("history trả tự động = %+v", h)
	}
	a.must(t, a.mgrA, "/return-result", `{}`, http.StatusConflict)
	// Email công dân nhận được đúng là email kết quả "đã được duyệt" kèm ghi chú.
	sent := a.mail.Sent()
	if last := sent[len(sent)-1]; !strings.Contains(last.Subject, a.code+" đã được duyệt") || !strings.Contains(last.Body, "Nhận tại quầy") {
		t.Errorf("email kết quả = %+v", last)
	}
}

// Từ chối cũng tự trả sau khi email "bị từ chối" gửi xong.
func TestAdminApplicationAutoReturnAPI_RejectEmailReturnsApplication(t *testing.T) {
	a := newWorkflowAPI(t)
	a.must(t, a.staffA, "/reject", `{"reason":"Thiếu giấy tờ"}`, http.StatusOK)
	a.emails.Wait()
	var app models.Application
	testutil.RequireOK(t, a.db.First(&app, a.appID))
	if app.Status != models.StatusRejected || app.ReturnedAt == nil {
		t.Errorf("status %s, returned_at %v", app.Status, app.ReturnedAt)
	}
	sent := a.mail.Sent()
	if last := sent[len(sent)-1]; !strings.Contains(last.Subject, a.code+" bị từ chối") || !strings.Contains(last.Body, "Thiếu giấy tờ") {
		t.Errorf("email kết quả = %+v", last)
	}
}

// D1: công dân tắt email → response duyệt đã có returned_at, không cần chờ email.
func TestAdminApplicationAutoReturnAPI_EmailOffReturnsInApproveResponse(t *testing.T) {
	a := newWorkflowAPI(t)
	testutil.RequireOK(t, a.db.Model(&models.Citizen{}).Where("id = ?", a.citizen).Update("email_notifications", false))
	a.setApp(t, map[string]any{"assignee_id": a.mgrA.ID})
	res := a.must(t, a.mgrA, "/approve", `{}`, http.StatusOK)
	if res.JSON["returned_at"] == nil || len(allowed(res)) != 0 {
		t.Errorf("approve: %s", res.Body)
	}
}
