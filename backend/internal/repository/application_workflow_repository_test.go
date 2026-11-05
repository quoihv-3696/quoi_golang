package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func reloadApp(t *testing.T, f *testutil.AdminScope, id uint) models.Application {
	t.Helper()
	var a models.Application
	if err := f.DB.First(&a, id).Error; err != nil {
		t.Fatal(err)
	}
	return a
}

func TestApplicationRepository_UpdateStatusFieldsIsConditional(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	repo := repository.NewApplicationRepository(f.DB)
	ctx := context.Background()
	now := time.Now()
	// Sai trạng thái nguồn: không ghi gì.
	ok, err := repo.UpdateStatusFields(ctx, f.A1.ID, models.StatusProcessing, models.StatusRejected, map[string]any{"rejection_reason": "x"})
	if err != nil || ok {
		t.Fatalf("sai from: %v, %v; muốn false", ok, err)
	}
	if got := reloadApp(t, f, f.A1.ID); got.Status != models.StatusReceived || got.RejectionReason != nil {
		t.Errorf("hồ sơ bị đổi dù sai from: %+v", got)
	}
	ok, err = repo.UpdateStatusFields(ctx, f.A1.ID, models.StatusReceived, models.StatusApproved,
		map[string]any{"result_note": nil, "decided_at": now})
	if err != nil || !ok {
		t.Fatalf("đúng from: %v, %v; muốn true", ok, err)
	}
	if got := reloadApp(t, f, f.A1.ID); got.Status != models.StatusApproved || got.ResultNote != nil || got.DecidedAt == nil {
		t.Errorf("sau khi duyệt: %+v", got)
	}
}

func TestApplicationRepository_MarkReturnedOnlyOnce(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	repo := repository.NewApplicationRepository(f.DB)
	ctx := context.Background()
	if ok, err := repo.MarkReturned(ctx, f.A1.ID, time.Now()); err != nil || !ok {
		t.Fatalf("lần đầu: %v, %v", ok, err)
	}
	if ok, err := repo.MarkReturned(ctx, f.A1.ID, time.Now()); err != nil || ok {
		t.Errorf("lần hai: %v, %v; muốn false (đã trả)", ok, err)
	}
	if got := reloadApp(t, f, f.A1.ID); got.ReturnedAt == nil {
		t.Error("returned_at vẫn NULL")
	}
}

// Chuyển hồ sơ giữ trạng thái (from == to) mà đổi người giữ và đặt lại "chưa xem" trong cùng câu UPDATE.
func TestApplicationRepository_UpdateStatusFieldsReassignsAndResetsSeen(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	repo := repository.NewApplicationRepository(f.DB)
	ctx := context.Background()
	if err := repo.MarkSeen(ctx, f.StaffA1.ID, f.A1.ID); err != nil {
		t.Fatal(err)
	}
	status := reloadApp(t, f, f.A1.ID).Status
	ok, err := repo.UpdateStatusFields(ctx, f.A1.ID, status, status,
		map[string]any{"assignee_id": f.StaffB.ID, "assignee_seen_at": nil})
	if err != nil || !ok {
		t.Fatalf("ok %v, err %v", ok, err)
	}
	got := reloadApp(t, f, f.A1.ID)
	if got.Status != status || got.AssigneeID == nil || *got.AssigneeID != f.StaffB.ID || got.AssigneeSeenAt != nil {
		t.Errorf("status %s, assignee %v, seen %v; muốn %s, StaffB và NULL", got.Status, got.AssigneeID, got.AssigneeSeenAt, status)
	}
	if n, err := repo.CountUnseen(ctx, f.StaffB.ID); err != nil || n != 3 { // StaffB giữ OtherB, Moved và A1 vừa nhận
		t.Errorf("unseen của B = %d, %v; muốn 3", n, err)
	}
}

func TestApplicationRepository_FindAdminDetailHasHolderDepartment(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	repo := repository.NewApplicationRepository(f.DB)
	scope := repository.ScopeActor{ID: f.Super.ID, Role: f.Super.Role}
	// Moved: hồ sơ của dịch vụ phòng B, đang ở StaffB (phòng B).
	d, err := repo.FindAdminDetail(context.Background(), scope, f.Moved.ID)
	if err != nil || d.AssigneeDepartmentID == nil || *d.AssigneeDepartmentID != f.DeptB.ID {
		t.Fatalf("Moved: %v, %v; muốn phòng B", d, err)
	}
	// Unassigned: chưa giao nên không có phòng người giữ.
	if d, err = repo.FindAdminDetail(context.Background(), scope, f.Unassigned.ID); err != nil || d.AssigneeDepartmentID != nil {
		t.Errorf("Unassigned: %v, %v; muốn nil", d, err)
	}
	// Người giữ không thuộc phòng nào: nil.
	testutil.RequireOK(t, f.DB.Model(&models.StaffAccount{}).Where("id = ?", f.StaffB.ID).Update("department_id", nil))
	if d, err = repo.FindAdminDetail(context.Background(), scope, f.Moved.ID); err != nil || d.AssigneeDepartmentID != nil {
		t.Errorf("người giữ không có phòng: %v, %v; muốn nil", d, err)
	}
}
