package services_test

import (
	"fmt"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

const (
	noteAutoEmailed = "Tự động trả kết quả sau khi gửi email cho công dân"
	noteAutoNoEmail = "Tự động trả kết quả (công dân không nhận email)"
)

func (f *workflowFixture) returnResultLogs(t *testing.T) []models.ActivityLog {
	t.Helper()
	var logs []models.ActivityLog
	testutil.RequireOK(t, f.db.Where("action = ? AND entity_id = ?", models.ActionApplicationReturnResult, f.app.ID).
		Order("id").Find(&logs))
	return logs
}

func (f *workflowFixture) returnHistories(t *testing.T) []models.ApplicationHistory {
	t.Helper()
	var hs []models.ApplicationHistory
	for _, h := range f.histories(t) {
		if h.Action == models.ActionReturnResult {
			hs = append(hs, h)
		}
	}
	return hs
}

// wantAutoReturned đòi hồ sơ đã được trả tự động bởi decider: returned_at, đúng một history return_result (actor =
// decider, note đúng loại) và đúng một activity log cùng actor.
func (f *workflowFixture) wantAutoReturned(t *testing.T, decider *models.StaffAccount, note string) {
	t.Helper()
	if app := f.reload(t); app.ReturnedAt == nil {
		t.Fatalf("hồ sơ chưa được trả: %+v", app)
	}
	hs := f.returnHistories(t)
	if len(hs) != 1 || hs[0].StaffAccountID == nil || *hs[0].StaffAccountID != decider.ID || hs[0].Note == nil ||
		*hs[0].Note != note || hs[0].FromStatus != nil || hs[0].ToStatus != nil {
		t.Errorf("history return_result = %+v, muốn 1 dòng của staff %d, note %q", hs, decider.ID, note)
	}
	logs := f.returnResultLogs(t)
	if len(logs) != 1 || logs[0].ActorID == nil || *logs[0].ActorID != decider.ID ||
		logs[0].ActorType == nil || *logs[0].ActorType != models.ActorStaff {
		t.Errorf("activity log return_result = %+v, muốn 1 dòng của staff %d", logs, decider.ID)
	}
}

func TestAutoReturn_EmailDeliveredReturnsApplication(t *testing.T) {
	cases := []struct {
		name   string
		act    func(f *workflowFixture) (*dto.AdminApplicationDetailResponse, error)
		status models.StatusCode
	}{
		{"approve", func(f *workflowFixture) (*dto.AdminApplicationDetailResponse, error) {
			return f.wf.Approve(as(f.mgr), f.mgr, f.app.ID, "")
		}, models.StatusApproved},
		{"reject", func(f *workflowFixture) (*dto.AdminApplicationDetailResponse, error) {
			return f.wf.Reject(as(f.mgr), f.mgr, f.app.ID, "Không đủ điều kiện")
		}, models.StatusRejected},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newWorkflowFixture(t)
			f.holdBy(t, f.mgr)
			if _, err := c.act(f); err != nil {
				t.Fatal(err)
			}
			if app := f.reload(t); app.ReturnedAt != nil {
				t.Fatalf("hồ sơ đã trả trước khi notification.emailed tới: %+v", app)
			}
			f.deliverLastEmail(t) // notification-service gửi xong → event notification.emailed
			f.wantAutoReturned(t, f.mgr, noteAutoEmailed)
			ns := f.notifications(t)
			if app := f.reload(t); app.Status != c.status || ns[len(ns)-1].EmailedAt == nil {
				t.Errorf("status %s, notification %+v", app.Status, ns[len(ns)-1])
			}
			if logs := f.returnResultLogs(t); logs[0].Description == "" || logs[0].Description == "Trả kết quả hồ sơ "+f.app.Code {
				t.Errorf("mô tả log không phân biệt trả tự động: %q", logs[0].Description)
			}
			// Hồ sơ đã đóng: nút trả tay dự phòng bị 409.
			_, err := f.wf.ReturnResult(as(f.mgr), f.mgr, f.app.ID, "")
			wantAppErr(t, err, 409)
		})
	}
}

// D1: không có email để chờ → response duyệt / từ chối đã có returned_at, không worker nào chạy.
func TestAutoReturn_NoEmailReturnsInDecisionResponse(t *testing.T) {
	cases := map[string]func(t *testing.T, f *workflowFixture){
		"email_notifications tắt": func(t *testing.T, f *workflowFixture) {
			testutil.RequireOK(t, f.db.Model(f.citizen).Update("email_notifications", false))
		},
		"không có địa chỉ email": func(t *testing.T, f *workflowFixture) {
			testutil.RequireOK(t, f.db.Model(f.citizen).Update("email", ""))
		},
	}
	for name, setup := range cases {
		for _, reject := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/reject=%v", name, reject), func(t *testing.T) {
				f := newWorkflowFixture(t)
				setup(t, f)
				f.holdBy(t, f.mgr)
				var d *dto.AdminApplicationDetailResponse
				var err error
				if reject {
					d, err = f.wf.Reject(as(f.mgr), f.mgr, f.app.ID, "Không đủ điều kiện")
				} else {
					d, err = f.wf.Approve(as(f.mgr), f.mgr, f.app.ID, "")
				}
				if err != nil {
					t.Fatal(err)
				}
				if d.ReturnedAt == nil || len(d.AllowedActions) != 0 {
					t.Errorf("response: returned_at %v, allowed %v", d.ReturnedAt, d.AllowedActions)
				}
				f.wantAutoReturned(t, f.mgr, noteAutoNoEmail)
				hs := f.histories(t)
				if n := len(hs); hs[n-2].Action == models.ActionReturnResult || hs[n-1].Action != models.ActionReturnResult {
					t.Errorf("thứ tự history: %+v", hs)
				}
				if e := f.lastEmailBlock(t); e == nil || e.Deliver || e.To != "" {
					t.Errorf("khối email = %+v; muốn deliver = false, không dữ liệu", e)
				}
			})
		}
	}
}

// Email chưa gửi xong (notification-service lỗi / chưa có event notification.emailed): không trả, emailed_at trống; trả tay
// dự phòng vẫn chạy.
func TestAutoReturn_EmailNotDeliveredLeavesApplicationForManualReturn(t *testing.T) {
	f := newWorkflowFixture(t)
	f.holdBy(t, f.mgr)
	if _, err := f.wf.Approve(as(f.mgr), f.mgr, f.app.ID, ""); err != nil {
		t.Fatal(err)
	}
	ns := f.notifications(t)
	if app := f.reload(t); app.ReturnedAt != nil || ns[len(ns)-1].EmailedAt != nil || len(f.returnHistories(t)) != 0 {
		t.Fatalf("returned_at %v, notification %+v", app.ReturnedAt, ns[len(ns)-1])
	}
	d, err := f.wf.ReturnResult(as(f.mgr), f.mgr, f.app.ID, "Trả tay")
	if err != nil || d.ReturnedAt == nil {
		t.Fatalf("trả tay: %v, %+v", err, d)
	}
}

// Thông báo đã nhận / yêu cầu bổ sung không bao giờ trả kết quả dù email gửi thành công.
func TestAutoReturn_NonResultNoticesNeverReturn(t *testing.T) {
	f := newWorkflowFixture(t)
	if _, err := f.wf.RequestSupplement(as(f.staff), f.staff, f.app.ID, "Bổ sung CT01"); err != nil {
		t.Fatal(err)
	}
	for _, n := range f.notifications(t) {
		f.deliverEmail(t, n.ID)
	}
	if app := f.reload(t); app.ReturnedAt != nil || len(f.returnHistories(t)) != 0 {
		t.Errorf("returned_at %v", app.ReturnedAt)
	}
	for _, n := range f.notifications(t) {
		if n.EmailedAt == nil {
			t.Errorf("emailed_at của %s phải được ghi: %+v", n.Type, n)
		}
	}
}
