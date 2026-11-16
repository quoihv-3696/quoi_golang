package services_test

import (
	"sync"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Hai thao tác cùng lúc trên một hồ sơ (double-click, hai cán bộ): cả hai qua cổng precheck rồi chờ khóa dòng hồ sơ;
// đúng một bên thắng, bên kia hỏi lại workflow trên dòng đã khóa và nhận 409. Chỉ một history và một thông báo.
func TestWorkflow_TwoConcurrentRejectsOnlyOneWins(t *testing.T) {
	f := newWorkflowFixture(t)
	_, release := f.lockApplication(t)
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := f.wf.Reject(as(f.staff), f.staff, f.app.ID, "Không đủ điều kiện")
			results <- err
		}()
	}
	waitUntilWaitingForLocks(t, f.myAppFixture, 2)
	release()
	wg.Wait()
	close(results)

	wins, conflicts := 0, 0
	for err := range results {
		if err == nil {
			wins++
			continue
		}
		wantAppErr(t, err, 409)
		conflicts++
	}
	if wins != 1 || conflicts != 1 {
		t.Fatalf("%d lần thắng, %d lần 409; muốn 1 và 1", wins, conflicts)
	}
	var rejects int64
	f.db.Model(&models.ApplicationHistory{}).Where("action = ?", models.ActionReject).Count(&rejects)
	if rejects != 1 || len(f.notifications(t)) != 2 { // received + rejected
		t.Errorf("%d history reject, %d thông báo; muốn 1 và 2", rejects, len(f.notifications(t)))
	}
}

// Người giữ đổi sau khi precheck: thao tác chờ khóa, hỏi lại workflow trên dòng đã khóa và nhận 409 (không phải 403, không
// ghi gì). Bỏ bước hỏi lại thì manager cũ vẫn duyệt được hồ sơ không còn của mình.
func TestWorkflow_RecheckUnderLockTurnsConcurrentChangeIntoConflict(t *testing.T) {
	f := newWorkflowFixture(t)
	f.holdBy(t, f.mgr)
	tx, release := f.lockApplication(t)
	done := make(chan error, 1)
	go func() {
		_, err := f.wf.Approve(as(f.mgr), f.mgr, f.app.ID, "")
		done <- err
	}()
	waitUntilWaitingForLocks(t, f.myAppFixture, 1)
	testutil.RequireOK(t, tx.Exec("UPDATE applications SET assignee_id = ? WHERE id = ?", f.ktMgr.ID, f.app.ID))
	testutil.RequireOK(t, tx.Commit())
	release()
	e := wantAppErr(t, <-done, 409)
	if app := f.reload(t); app.Status != models.StatusReceived || len(f.histories(t)) != 1 || e.Message == "" {
		t.Errorf("status %s, %d history", app.Status, len(f.histories(t)))
	}
}

// forwardRacing chạy Forward staff → to trong lúc một transaction khác đang giữ khóa dòng hồ sơ, chạy mutate (người nhận bị
// xóa / khóa) rồi mới nhả khóa: Forward khóa hồ sơ xong mới khóa người nhận nên thấy kết quả đã commit.
func (f *workflowFixture) forwardRacing(t *testing.T, to *models.StaffAccount, mutate func()) error {
	t.Helper()
	_, release := f.lockApplication(t)
	done := make(chan error, 1)
	go func() {
		_, err := f.forward(f.staff, to, "")
		done <- err
	}()
	waitUntilWaitingForLocks(t, f.myAppFixture, 1)
	mutate()
	release()
	return <-done
}

// Thứ tự khóa phase 10 (a): người nhận bị xóa bởi thao tác commit trước → Forward 422, hồ sơ không đổi người giữ.
func TestWorkflowForward_RecipientDeletedFirstIsRejected(t *testing.T) {
	f := newWorkflowFixture(t)
	activity := services.NewActivityLogService(repository.NewActivityLogRepository(f.db))
	admin := services.NewStaffAccountAdminService(repository.NewDepartmentStore(f.db), activity, nil, newTestRevoker(f.db))
	err := f.forwardRacing(t, f.ktStaff, func() {
		if err := admin.Delete(as(f.super), f.super.ID, f.ktStaff.ID); err != nil {
			t.Errorf("xóa cán bộ: %v", err)
		}
	})
	wantFieldError(t, err, 422, "to_staff_account_id")
	if app := f.reload(t); app.AssigneeID == nil || *app.AssigneeID != f.staff.ID || app.Status != models.StatusReceived {
		t.Errorf("hồ sơ đã đổi: %+v", app)
	}
}

func TestWorkflowForward_RecipientLockedFirstIsRejected(t *testing.T) {
	f := newWorkflowFixture(t)
	err := f.forwardRacing(t, f.ktStaff, func() {
		testutil.RequireOK(t, f.db.Model(f.ktStaff).Update("status", models.AccountLocked))
	})
	wantFieldError(t, err, 422, "to_staff_account_id")
}

// (b): Forward commit trước → xóa cán bộ nhận sau đó 409 (còn hồ sơ chưa trả kết quả), người nhận vẫn giữ hồ sơ.
func TestWorkflowForward_CommittedFirstBlocksStaffDeletion(t *testing.T) {
	f := newWorkflowFixture(t)
	if _, err := f.forward(f.staff, f.ktStaff, ""); err != nil {
		t.Fatal(err)
	}
	activity := services.NewActivityLogService(repository.NewActivityLogRepository(f.db))
	admin := services.NewStaffAccountAdminService(repository.NewDepartmentStore(f.db), activity, nil, newTestRevoker(f.db))
	wantAppErr(t, admin.Delete(as(f.super), f.super.ID, f.ktStaff.ID), 409)
	if app := f.reload(t); app.AssigneeID == nil || *app.AssigneeID != f.ktStaff.ID {
		t.Errorf("assignee = %v", app.AssigneeID)
	}
}

// Chuyển hồ sơ và công dân nộp bổ sung cùng lúc (cùng khóa dòng hồ sơ trước): không deadlock, cả hai thành công.
func TestWorkflowForward_ConcurrentWithCitizenSupplementDoesNotDeadlock(t *testing.T) {
	f := newWorkflowFixture(t)
	f.requireSupplement(t)
	f.holdBy(t, f.staff)
	_, release := f.lockApplication(t)
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, err := f.forward(f.staff, f.ktStaff, "")
		errs <- err
	}()
	go func() {
		defer wg.Done()
		errs <- f.supplement("bổ sung", supplementParts())
	}()
	waitUntilWaitingForLocks(t, f.myAppFixture, 2)
	release()
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("một bên lỗi: %v", err)
		}
	}
	if app := f.reload(t); app.Status != models.StatusProcessing || app.AssigneeID == nil || *app.AssigneeID != f.ktStaff.ID {
		t.Errorf("hồ sơ = status %s, assignee %v", app.Status, app.AssigneeID)
	}
}

// Giao dịch quá hạn → 503, không ghi gì.
func TestWorkflow_TransactionTimeoutIs503(t *testing.T) {
	f := newWorkflowFixture(t)
	services.SetWorkflowTxTimeout(f.wf, 100*time.Millisecond)
	_, release := f.lockApplication(t)
	defer release()
	_, err := f.wf.Reject(as(f.staff), f.staff, f.app.ID, "x")
	wantAppErr(t, err, 503)
	if f.reload(t).Status != models.StatusReceived {
		t.Error("hồ sơ đã đổi")
	}
}
