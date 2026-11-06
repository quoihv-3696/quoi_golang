package repository_test

import (
	"context"
	"slices"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func exportApps(t *testing.T, f *testutil.AdminScope, who *models.StaffAccount, filter repository.AdminApplicationFilter, size int) []repository.ApplicationExportRow {
	t.Helper()
	repo := repository.NewApplicationRepository(f.DB)
	return collect(t, size, func(r repository.ApplicationExportRow) uint { return r.ID },
		func(ctx context.Context, after uint, limit int) ([]repository.ApplicationExportRow, error) {
			return repo.ExportBatch(ctx, scopeActor(who), filter, after, limit)
		})
}

func exportIDs(rows []repository.ApplicationExportRow) []uint {
	ids := make([]uint, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	return ids
}

func TestApplicationExportBatch_SuperAdminSkipsDeleted(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	for _, size := range []int{1, 3, 500} {
		rows := exportApps(t, f, f.Super, repository.AdminApplicationFilter{Tab: repository.TabAll}, size)
		if len(rows) != 7 || slices.Contains(exportIDs(rows), f.Deleted.ID) {
			t.Errorf("size %d: ids %v (hồ sơ xóa mềm %d)", size, exportIDs(rows), f.Deleted.ID)
		}
	}
}

func TestApplicationExportBatch_ManagerOnlySeesScope(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	rows := exportApps(t, f, f.MgrA, repository.AdminApplicationFilter{Tab: repository.TabAll}, 2)
	want := visibleIDs(t, f, f.MgrA)
	if got := exportIDs(rows); !slices.Equal(got, want) {
		t.Errorf("export %v; scope %v", got, want)
	}
	if slices.Contains(exportIDs(rows), f.OtherB.ID) {
		t.Error("hồ sơ phòng khác (OtherB) lọt vào export của manager")
	}
}

func TestApplicationExportBatch_FilterAndColumns(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	rows := exportApps(t, f, f.Super, repository.AdminApplicationFilter{Tab: repository.TabAll, ServiceTypeID: f.SvcA.ID,
		Status: models.StatusApproved}, 2)
	if len(rows) != 1 || rows[0].ID != f.Returned.ID {
		t.Fatalf("lọc dịch vụ A + approved: %v", exportIDs(rows))
	}
	r := rows[0]
	if r.Code != f.Returned.Code || r.ServiceTypeCode != "SA" || r.ServiceTypeName != f.SvcA.Name || r.DepartmentCode != "A" ||
		r.CitizenFullName != "Công dân mẫu" || r.Status != "approved" || r.DecidedAt == nil || r.ReturnedAt == nil ||
		r.AssigneeFullName != f.StaffA1.FullName || r.CitizenIDNumber == "" {
		t.Errorf("cột: %+v", r)
	}
	un := exportApps(t, f, f.Super, repository.AdminApplicationFilter{Tab: repository.TabAll, ServiceTypeID: f.SvcA.ID,
		AssigneeID: 0, Status: models.StatusReceived}, 10)
	for _, r := range un {
		if r.ID == f.Unassigned.ID && r.AssigneeFullName != "" {
			t.Errorf("hồ sơ chưa giao phải có assignee trống: %q", r.AssigneeFullName)
		}
	}
}
