package services_test

import (
	"fmt"
	"sync"
	"testing"
)

// approveAwaitingEmail duyệt hồ sơ do mgr giữ: công dân có email nên hồ sơ chờ notification.emailed (chưa tự trả).
func (f *workflowFixture) approveAwaitingEmail(t *testing.T) {
	t.Helper()
	f.holdBy(t, f.mgr)
	if _, err := f.wf.Approve(as(f.mgr), f.mgr, f.app.ID, ""); err != nil {
		t.Fatal(err)
	}
	if app := f.reload(t); app.ReturnedAt != nil {
		t.Fatalf("hồ sơ đã trả trước khi có notification.emailed: %+v", app)
	}
}

// Trả tay khi email còn đang gửi: event notification.emailed tới sau thấy đã trả → chỉ ghi emailed_at, không history trùng.
func TestAutoReturn_ManualReturnBeforeDeliveryMakesEmailedEventNoOp(t *testing.T) {
	f := newWorkflowFixture(t)
	f.approveAwaitingEmail(t)
	if _, err := f.wf.ReturnResult(as(f.mgr), f.mgr, f.app.ID, "Trả tay"); err != nil {
		t.Fatal(err)
	}
	returnedAt := f.reload(t).ReturnedAt
	f.deliverLastEmail(t)

	hs := f.returnHistories(t)
	ns := f.notifications(t)
	app := f.reload(t)
	if len(hs) != 1 || hs[0].Note == nil || *hs[0].Note != "Trả tay" || len(f.returnResultLogs(t)) != 1 {
		t.Errorf("history return_result = %+v, muốn đúng 1 dòng của trả tay", hs)
	}
	if app.ReturnedAt == nil || !app.ReturnedAt.Equal(*returnedAt) || ns[len(ns)-1].EmailedAt == nil {
		t.Errorf("returned_at %v (trước %v), notification %+v", app.ReturnedAt, returnedAt, ns[len(ns)-1])
	}
}

// Đua: event notification.emailed và trả tay chạy cùng lúc (-race): luôn đúng một history return_result; lỗi duy nhất
// cho phép là 409 của trả tay. Mỗi lần lặp là một subtest vì testutil.DB giữ advisory lock tới hết (sub)test.
func TestAutoReturn_RaceWithManualReturnWritesOneHistory(t *testing.T) {
	for i := range 5 {
		t.Run(fmt.Sprintf("lan_%d", i), func(t *testing.T) {
			f := newWorkflowFixture(t)
			f.approveAwaitingEmail(t)
			ns := f.notifications(t)
			last := ns[len(ns)-1]
			var wg sync.WaitGroup
			var manualErr, emailedErr error
			wg.Add(2)
			go func() {
				defer wg.Done()
				_, manualErr = f.wf.ReturnResult(as(f.mgr), f.mgr, f.app.ID, "Trả tay")
			}()
			go func() {
				defer wg.Done()
				emailedErr = f.emailedService().Apply(t.Context(), last.ID, f.app.SubmittedAt)
			}()
			wg.Wait()
			if emailedErr != nil {
				t.Fatalf("notification.emailed: %v", emailedErr)
			}
			if manualErr != nil {
				wantAppErr(t, manualErr, 409)
			}
			if hs := f.returnHistories(t); len(hs) != 1 || f.reload(t).ReturnedAt == nil {
				t.Fatalf("%d history return_result, muốn 1", len(hs))
			}
			if ns := f.notifications(t); ns[len(ns)-1].EmailedAt == nil {
				t.Fatal("thiếu emailed_at")
			}
		})
	}
}
