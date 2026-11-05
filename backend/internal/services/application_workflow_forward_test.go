package services_test

import (
	"math"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestWorkflowForward_HolderForwardsAndRecipientSeesNewApplication(t *testing.T) {
	f := newWorkflowFixture(t)
	// Người giữ đã mở hồ sơ: sau khi chuyển, người nhận phải thấy hồ sơ là mới (seen NULL).
	testutil.RequireOK(t, f.db.Model(&models.Application{}).Where("id = ?", f.app.ID).Update("assignee_seen_at", f.app.SubmittedAt))
	apps := repoApps(f)
	before, err := apps.CountUnseen(as(f.ktStaff), f.ktStaff.ID)
	if err != nil || before != 0 {
		t.Fatalf("unseen trước = %d, %v", before, err)
	}
	d, err := f.forward(f.staff, f.ktStaff, "  Nhờ phòng KT xem  ")
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != "processing" || d.Assignee == nil || d.Assignee.ID != f.ktStaff.ID {
		t.Errorf("detail = %+v", d)
	}
	app := f.reload(t)
	if app.Status != models.StatusProcessing || app.AssigneeID == nil || *app.AssigneeID != f.ktStaff.ID || app.AssigneeSeenAt != nil {
		t.Errorf("hồ sơ = status %s, assignee %v, seen %v", app.Status, app.AssigneeID, app.AssigneeSeenAt)
	}
	if after, _ := apps.CountUnseen(as(f.ktStaff), f.ktStaff.ID); after != 1 {
		t.Errorf("unseen của người nhận = %d; muốn 1", after)
	}
	hs := f.histories(t)
	last := hs[len(hs)-1]
	if last.Action != models.ActionForward || last.StaffAccountID == nil || *last.StaffAccountID != f.staff.ID ||
		last.RecipientID == nil || *last.RecipientID != f.ktStaff.ID || last.Note == nil || *last.Note != "Nhờ phòng KT xem" ||
		last.FromStatus == nil || *last.FromStatus != models.StatusReceived || last.ToStatus == nil || *last.ToStatus != models.StatusProcessing {
		t.Errorf("history = %+v", last)
	}
	logs := activityLogs(t, f.db)
	if n := len(logs); n == 0 || logs[n-1].Action != models.ActionApplicationForward ||
		!strings.Contains(logs[n-1].Description, f.app.Code) || !strings.Contains(logs[n-1].Description, f.ktStaff.FullName) ||
		strings.Contains(logs[n-1].Description, "Nhờ phòng KT") {
		t.Errorf("activity log = %+v", logs)
	}
	f.emails.Wait()
	if len(f.mail.Sent()) != 1 { // chỉ email xác nhận lúc nộp; chuyển nội bộ không gửi công dân
		t.Errorf("%d email; muốn 1", len(f.mail.Sent()))
	}
}

// Ở trạng thái khác received, chuyển chỉ đổi người giữ: from / to_status của history NULL.
func TestWorkflowForward_KeepsOtherStatuses(t *testing.T) {
	f := newWorkflowFixture(t)
	f.requireSupplement(t)
	if _, err := f.forward(f.staff, f.ktStaff, ""); err != nil {
		t.Fatal(err)
	}
	hs := f.histories(t)
	last := hs[len(hs)-1]
	if f.reload(t).Status != models.StatusSupplementRequired || last.FromStatus != nil || last.ToStatus != nil || last.Note != nil {
		t.Errorf("status %s, history %+v", f.reload(t).Status, last)
	}
}

func TestWorkflowForward_RecipientValidation(t *testing.T) {
	f := newWorkflowFixture(t)
	noDept := testutil.Staff(t, f.db, "nodept@dvc.local", models.RoleStaff, nil)
	locked := testutil.Staff(t, f.db, "locked@dvc.local", models.RoleStaff, &f.kt.ID)
	gone := testutil.Staff(t, f.db, "gone@dvc.local", models.RoleStaff, &f.kt.ID)
	testutil.RequireOK(t, f.db.Model(locked).Update("status", models.AccountLocked))
	testutil.RequireOK(t, f.db.Delete(gone))
	// "vượt bigint": id lớn hơn MaxInt64 vẫn decode được vào uint nhưng pgx không mã hóa được (sẽ thành 500).
	cases := map[string]uint{"không chọn": 0, "chính mình": f.staff.ID, "người đang giữ": f.staff.ID, "super admin": f.super.ID,
		"chưa có phòng": noDept.ID, "bị khóa": locked.ID, "đã xóa": gone.ID, "không có": 999999, "vượt bigint": math.MaxUint64}
	for name, to := range cases {
		_, err := f.wf.Forward(as(f.staff), f.staff, f.app.ID, dto.ForwardApplicationRequest{ToStaffAccountID: to})
		if err == nil {
			t.Errorf("%s: không có lỗi", name)
			continue
		}
		wantFieldError(t, err, 422, "to_staff_account_id")
	}
	// Manager của phòng hồ sơ chuyển cho chính người đang giữ: cũng 422.
	_, err := f.wf.Forward(as(f.mgr), f.mgr, f.app.ID, dto.ForwardApplicationRequest{ToStaffAccountID: f.staff.ID})
	wantFieldError(t, err, 422, "to_staff_account_id")
	if f.reload(t).Status != models.StatusReceived || len(f.histories(t)) != 1 {
		t.Error("lỗi 422 vẫn để lại thay đổi")
	}
}

func TestWorkflowForward_MessageValidation(t *testing.T) {
	f := newWorkflowFixture(t)
	_, err := f.forward(f.staff, f.ktStaff, strings.Repeat("x", 2001))
	wantFieldError(t, err, 422, "message")
	_, err = f.forward(f.staff, f.ktStaff, "có\x00ký tự lạ")
	wantFieldError(t, err, 422, "message")
}

func TestWorkflowForward_WhoMay(t *testing.T) {
	f := newWorkflowFixture(t)
	// Staff không giữ và không được xem hồ sơ: 404.
	_, err := f.forward(f.ktStaff, f.ktMgr, "")
	wantAppErr(t, err, 404)
	// Manager phòng hồ sơ (không giữ) chuyển được.
	if _, err := f.forward(f.mgr, f.ktStaff, ""); err != nil {
		t.Fatalf("manager phòng hồ sơ: %v", err)
	}
	// Hồ sơ đang ở ktStaff: manager phòng KT (phòng người đang giữ) chuyển được dù không giữ.
	if _, err := f.forward(f.ktMgr, f.mgr, "trả lại"); err != nil {
		t.Fatalf("manager phòng người giữ: %v", err)
	}
	// Super admin chuyển được; staff từng thao tác nhưng không còn giữ → 403.
	if _, err := f.forward(f.super, f.ktStaff, ""); err != nil {
		t.Fatalf("super admin: %v", err)
	}
	_, err = f.forward(f.staff, f.ktMgr, "")
	wantAppErr(t, err, 403)
}

func TestWorkflowForward_ErrorOrder(t *testing.T) {
	f := newWorkflowFixture(t)
	// 403 đứng trước 422: người không được chuyển gửi body sai vẫn nhận 403.
	f.holdBy(t, f.mgr)
	_, err := f.wf.Forward(as(f.staff), f.staff, f.app.ID, dto.ForwardApplicationRequest{ToStaffAccountID: 0})
	wantAppErr(t, err, 403)
	_, err = f.wf.Forward(as(f.mgr), f.mgr, f.app.ID, dto.ForwardApplicationRequest{ToStaffAccountID: 0})
	wantAppErr(t, err, 422)
	// Đóng hồ sơ: 409 đứng trước 422.
	testutil.RequireOK(t, f.db.Model(&models.Application{}).Where("id = ?", f.app.ID).
		Updates(map[string]any{"status": models.StatusApproved, "returned_at": f.app.SubmittedAt}))
	_, err = f.wf.Forward(as(f.mgr), f.mgr, f.app.ID, dto.ForwardApplicationRequest{ToStaffAccountID: 0})
	wantAppErr(t, err, 409)
	_, err = f.wf.Forward(as(f.mgr), f.mgr, 999999, dto.ForwardApplicationRequest{ToStaffAccountID: f.ktStaff.ID})
	wantAppErr(t, err, 404)
}
