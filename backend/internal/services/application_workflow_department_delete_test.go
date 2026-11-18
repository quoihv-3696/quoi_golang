package services_test

import (
	"context"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Chuyển hồ sơ cho cán bộ phòng khác ↔ xóa phòng của người nhận. Xóa phòng gỡ thành viên (UPDATE dòng cán bộ) rồi mới
// đếm hồ sơ thành viên đang giữ; chuyển hồ sơ khóa FOR SHARE người nhận và chỉ nhận cán bộ còn phòng.

func (f *workflowFixture) departments() *services.DepartmentService {
	return services.NewDepartmentService(repository.NewDepartmentStore(f.db), f.activity, nil)
}

// Xóa phòng commit trước → chuyển hồ sơ tới cán bộ vừa bị gỡ phòng 422, hồ sơ không đổi người giữ.
func TestWorkflowForward_RecipientDepartmentDeletedFirstIsRejected(t *testing.T) {
	f := newWorkflowFixture(t)
	err := f.forwardRacing(t, f.ktStaff, func() {
		if err := f.departments().Delete(as(f.super), f.kt.ID); err != nil {
			t.Errorf("xóa phòng: %v", err)
		}
	})
	wantFieldError(t, err, 422, "to_staff_account_id")
	if app := f.reload(t); app.AssigneeID == nil || *app.AssigneeID != f.staff.ID {
		t.Errorf("assignee = %v", app.AssigneeID)
	}
}

// Chuyển hồ sơ đang trong transaction (đã khóa người nhận, đã giao) khi xóa phòng chạy: xóa phòng chờ tới khi chuyển
// commit rồi thấy thành viên đang giữ hồ sơ → 409, phòng và người nhận không đổi.
func TestWorkflowForward_InFlightBlocksRecipientDepartmentDeletion(t *testing.T) {
	f := newWorkflowFixture(t)
	tx := f.db.Begin()
	defer tx.Rollback()
	if _, err := repository.NewStaffAccountRepository(tx).LockRecipient(context.Background(), f.ktStaff.ID); err != nil {
		t.Fatal(err)
	}
	testutil.RequireOK(t, tx.Model(&models.Application{}).Where("id = ?", f.app.ID).Update("assignee_id", f.ktStaff.ID))
	done := make(chan error, 1)
	go func() { done <- f.departments().Delete(as(f.super), f.kt.ID) }()
	waitUntilWaitingForLocks(t, f.myAppFixture, 1)
	testutil.RequireOK(t, tx.Commit())

	wantAppErr(t, <-done, 409)
	reload(t, f.db, f.kt, f.kt.ID)
	reload(t, f.db, f.ktStaff, f.ktStaff.ID)
	if f.kt.DeletedAt.Valid || f.ktStaff.DepartmentID == nil || *f.ktStaff.DepartmentID != f.kt.ID {
		t.Errorf("xóa phòng bị chặn thì không đổi gì: deleted %v, phòng người nhận %v", f.kt.DeletedAt.Valid, f.ktStaff.DepartmentID)
	}
}
