package services_test

import (
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
	"github.com/awesome-academy/quoi_golang/events"
)

func (f *workflowFixture) notifications(t *testing.T) []models.Notification {
	t.Helper()
	var ns []models.Notification
	if err := f.db.Where("application_id = ?", f.app.ID).Order("id").Find(&ns).Error; err != nil {
		t.Fatal(err)
	}
	return ns
}

func TestWorkflowRequestSupplement_NotifiesCitizen(t *testing.T) {
	f := newWorkflowFixture(t)
	d, err := f.wf.RequestSupplement(as(f.staff), f.staff, f.app.ID, "  Bổ sung CT01  ")
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != "supplement_required" || d.StatusName != "Yêu cầu bổ sung" {
		t.Errorf("detail = %s / %s", d.Status, d.StatusName)
	}
	hs := f.histories(t)
	last := hs[len(hs)-1]
	if last.Action != models.ActionRequestSupplement || last.RecipientID != nil || last.Note == nil || *last.Note != "Bổ sung CT01" ||
		last.FromStatus == nil || *last.FromStatus != models.StatusReceived || *last.ToStatus != models.StatusSupplementRequired {
		t.Errorf("history = %+v", last)
	}
	ns := f.notifications(t)
	if len(ns) != 2 || ns[1].Type != models.NotificationSupplementRequired || !strings.Contains(ns[1].Body, "Bổ sung CT01") {
		t.Fatalf("notifications = %+v", ns)
	}
	if e := f.lastEmailBlock(t); e == nil || !e.Deliver || e.To != f.citizen.Email {
		t.Errorf("khối email = %+v; muốn deliver = true tới %s", e, f.citizen.Email)
	}
	if ns[1].EmailedAt != nil {
		t.Error("emailed_at đã ghi trước khi notification-service gửi")
	}
	f.deliverLastEmail(t)
	if ns = f.notifications(t); ns[1].EmailedAt == nil {
		t.Error("emailed_at chưa ghi")
	}
	if logs := activityLogs(t, f.db); logs[len(logs)-1].Action != models.ActionApplicationRequestSupplement ||
		strings.Contains(logs[len(logs)-1].Description, "Bổ sung CT01") {
		t.Errorf("activity log = %+v", logs[len(logs)-1])
	}
}

func TestWorkflowReject_WritesDecisionColumnsFromSupplementRequired(t *testing.T) {
	f := newWorkflowFixture(t)
	// Reject ở supplement_required (công dân không bổ sung).
	f.requireSupplement(t)
	f.holdBy(t, f.staff)
	if _, err := f.wf.Reject(as(f.staff), f.staff, f.app.ID, " Giấy tờ hết hạn "); err != nil {
		t.Fatal(err)
	}
	f.deliverLastEmail(t) // email kết quả gửi xong thì tự trả kết quả
	app := f.reload(t)
	if app.Status != models.StatusRejected || app.RejectionReason == nil || *app.RejectionReason != "Giấy tờ hết hạn" ||
		app.DecidedAt == nil || app.ReturnedAt == nil {
		t.Errorf("sau từ chối: %+v", app)
	}
	ns := f.notifications(t)
	if last := ns[len(ns)-1]; last.Type != models.NotificationRejected || !strings.Contains(last.Body, "Giấy tờ hết hạn") {
		t.Errorf("notification = %+v", last)
	}

}

// Approve ở received khi người giữ là manager; note rỗng → result_note NULL.
func TestWorkflowApprove_FromReceivedWithEmptyNote(t *testing.T) {
	g := newWorkflowFixture(t)
	g.holdBy(t, g.mgr)
	if _, err := g.wf.Approve(as(g.mgr), g.mgr, g.app.ID, "   "); err != nil {
		t.Fatal(err)
	}
	app := g.reload(t)
	if app.Status != models.StatusApproved || app.ResultNote != nil || app.DecidedAt == nil {
		t.Errorf("sau duyệt: %+v", app)
	}
	// Email gửi xong thì tự trả hồ sơ (thêm history return_result): tìm dòng approve theo action.
	g.deliverLastEmail(t)
	var approve *models.ApplicationHistory
	for _, h := range g.histories(t) {
		if h.Action == models.ActionApprove {
			approve = &h
		}
	}
	if approve == nil || approve.Note != nil || *approve.ToStatus != models.StatusApproved {
		t.Errorf("history approve = %+v", approve)
	}
	if n := g.notifications(t); n[len(n)-1].Type != models.NotificationApproved {
		t.Errorf("notification = %+v", n)
	}
}

func TestWorkflowApprove_WithNoteStoresResultNote(t *testing.T) {
	f := newWorkflowFixture(t)
	f.holdBy(t, f.mgr)
	if _, err := f.wf.Approve(as(f.mgr), f.mgr, f.app.ID, "Nhận kết quả tại quầy"); err != nil {
		t.Fatal(err)
	}
	if app := f.reload(t); app.ResultNote == nil || *app.ResultNote != "Nhận kết quả tại quầy" {
		t.Errorf("result_note = %v", app.ResultNote)
	}
}

// Trả tay là đường dự phòng: email kết quả chưa gửi xong (chưa có notification.emailed) nên hồ sơ không tự trả.
func TestWorkflowReturnResult_ClosesWithoutNotification(t *testing.T) {
	f := newWorkflowFixture(t)
	f.holdBy(t, f.mgr)
	if _, err := f.wf.Approve(as(f.mgr), f.mgr, f.app.ID, ""); err != nil {
		t.Fatal(err)
	}
	mails, notes := len(outboxRows(t, f.db, events.TypeNotificationCreated)), len(f.notifications(t))
	d, err := f.wf.ReturnResult(as(f.mgr), f.mgr, f.app.ID, "Đã trả bản giấy")
	if err != nil {
		t.Fatal(err)
	}
	app := f.reload(t)
	h := f.histories(t)
	if d.ReturnedAt == nil || app.ReturnedAt == nil || app.Status != models.StatusApproved || len(d.AllowedActions) != 0 ||
		len(f.notifications(t)) != notes || len(outboxRows(t, f.db, events.TypeNotificationCreated)) != mails ||
		h[len(h)-1].Action != models.ActionReturnResult || h[len(h)-1].FromStatus != nil || h[len(h)-1].ToStatus != nil {
		t.Errorf("returned_at %v, status %s, allowed %v, history %+v", app.ReturnedAt, app.Status, d.AllowedActions, h[len(h)-1])
	}
	// Sau khi đóng: mọi thao tác 409.
	_, err = f.wf.ReturnResult(as(f.mgr), f.mgr, f.app.ID, "")
	wantAppErr(t, err, 409)
	_, err = f.forward(f.mgr, f.ktStaff, "")
	wantAppErr(t, err, 409)
}

func TestWorkflowDecisions_Validation(t *testing.T) {
	f := newWorkflowFixture(t)
	long := strings.Repeat("x", 2001)
	_, err := f.wf.RequestSupplement(as(f.staff), f.staff, f.app.ID, "   ")
	wantFieldError(t, err, 422, "note")
	_, err = f.wf.RequestSupplement(as(f.staff), f.staff, f.app.ID, long)
	wantFieldError(t, err, 422, "note")
	_, err = f.wf.Reject(as(f.staff), f.staff, f.app.ID, "")
	wantFieldError(t, err, 422, "reason")
	_, err = f.wf.Reject(as(f.staff), f.staff, f.app.ID, long)
	wantFieldError(t, err, 422, "reason")
	f.holdBy(t, f.mgr)
	_, err = f.wf.Approve(as(f.mgr), f.mgr, f.app.ID, long)
	wantFieldError(t, err, 422, "note")
	if app := f.reload(t); app.Status != models.StatusReceived || len(f.histories(t)) != 1 {
		t.Error("lỗi 422 vẫn để lại thay đổi")
	}
}

// Sai trạng thái: 409 đứng trước 422 (body sai trên hồ sơ không làm được thao tác đó vẫn nhận 409).
func TestWorkflowDecisions_WrongStateBeforeValidation(t *testing.T) {
	f := newWorkflowFixture(t)
	long := strings.Repeat("x", 2001)
	_, err := f.wf.ReturnResult(as(f.staff), f.staff, f.app.ID, long) // chưa có quyết định
	wantAppErr(t, err, 409)
	testutil.RequireOK(t, f.db.Model(&models.Application{}).Where("id = ?", f.app.ID).
		Updates(map[string]any{"status": models.StatusApproved, "decided_at": f.app.SubmittedAt}))
	_, err = f.wf.RequestSupplement(as(f.staff), f.staff, f.app.ID, "   ")
	wantAppErr(t, err, 409)
	_, err = f.wf.Reject(as(f.staff), f.staff, f.app.ID, "")
	wantAppErr(t, err, 409)
	f.holdBy(t, f.mgr)
	_, err = f.wf.Approve(as(f.mgr), f.mgr, f.app.ID, long)
	wantAppErr(t, err, 409)
}

func TestWorkflowDecisions_Permissions(t *testing.T) {
	f := newWorkflowFixture(t)
	_, err := f.wf.Approve(as(f.staff), f.staff, f.app.ID, "") // staff giữ hồ sơ nhưng không được duyệt
	wantAppErr(t, err, 403)
	_, err = f.wf.Reject(as(f.mgr), f.mgr, f.app.ID, "x") // manager phòng hồ sơ không giữ: không từ chối được
	wantAppErr(t, err, 403)
	_, err = f.wf.RequestSupplement(as(f.super), f.super, f.app.ID, "x") // super admin không phải người giữ
	wantAppErr(t, err, 403)
	_, err = f.wf.ReturnResult(as(f.staff), f.staff, f.app.ID, "") // chưa có quyết định
	wantAppErr(t, err, 409)
	_, err = f.wf.Reject(as(f.ktStaff), f.ktStaff, f.app.ID, "x") // ngoài phạm vi
	wantAppErr(t, err, 404)
	testutil.RequireOK(t, f.db.Delete(&models.Application{}, f.app.ID))
	_, err = f.wf.Reject(as(f.super), f.super, f.app.ID, "x") // đã xóa mềm
	wantAppErr(t, err, 404)
}

// Công dân tắt nhận email: thông báo trong hệ thống vẫn tạo, khối email deliver = false.
func TestWorkflowReject_EmailOffStillCreatesNotification(t *testing.T) {
	f := newWorkflowFixture(t)
	testutil.RequireOK(t, f.db.Model(f.citizen).Update("email_notifications", false))
	if _, err := f.wf.Reject(as(f.staff), f.staff, f.app.ID, "Không đủ điều kiện"); err != nil {
		t.Fatal(err)
	}
	ns := f.notifications(t)
	if e := f.lastEmailBlock(t); e == nil || e.Deliver || ns[len(ns)-1].Type != models.NotificationRejected || ns[len(ns)-1].EmailedAt != nil {
		t.Errorf("khối email %+v, notification %+v", e, ns[len(ns)-1])
	}
	// D1: không có email để chờ nên trả kết quả ngay (xem application_auto_return_test.go).
	if app := f.reload(t); app.ReturnedAt == nil {
		t.Errorf("công dân tắt email mà hồ sơ chưa được trả: %+v", app)
	}
}
