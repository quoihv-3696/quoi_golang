package repository_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func scopeActor(s *models.StaffAccount) repository.ScopeActor {
	return repository.ScopeActor{ID: s.ID, Role: s.Role, DepartmentID: s.DepartmentID}
}

// visibleIDs là id các hồ sơ thấy được qua ApplicationScope, sắp tăng dần.
func visibleIDs(t *testing.T, f *testutil.AdminScope, s *models.StaffAccount) []uint {
	t.Helper()
	var ids []uint
	if err := f.DB.Table("applications").Scopes(repository.ApplicationScope(scopeActor(s))).Order("applications.id").
		Pluck("applications.id", &ids).Error; err != nil {
		t.Fatal(err)
	}
	return ids
}

func idsOf(apps ...*models.Application) []uint {
	ids := make([]uint, len(apps))
	for i, a := range apps {
		ids[i] = a.ID
	}
	slices.Sort(ids)
	return ids
}

func TestApplicationScope_PerRole(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	cases := []struct {
		name string
		who  *models.StaffAccount
		want []*models.Application
	}{
		{"super admin thấy mọi hồ sơ chưa xóa", f.Super, []*models.Application{f.A1, f.A2, f.Unassigned, f.Moved, f.OtherB, f.MgrHeld, f.Returned}},
		{"manager: phòng mình + tôi giữ", f.MgrA, []*models.Application{f.A1, f.A2, f.Unassigned, f.Returned, f.MgrHeld}},
		{"staff: đang giữ + đã chuyển đi", f.StaffA1, []*models.Application{f.A1, f.Returned, f.Moved}},
		{"staff khác phòng chỉ thấy việc của mình", f.StaffA2, []*models.Application{f.A2}},
		{"staff phòng B: giữ + đã chuyển đi", f.StaffB, []*models.Application{f.Moved, f.OtherB, f.MgrHeld}},
		{"manager chưa thuộc phòng nào", f.MgrNoDept, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, want := visibleIDs(t, f, tc.who), idsOf(tc.want...); !slices.Equal(got, want) && (len(got) > 0 || len(want) > 0) {
				t.Errorf("thấy %v, muốn %v", got, want)
			}
		})
	}
}

func TestApplicationScope_ManagerSeesAppsHeldByDepartmentStaff(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	// Hồ sơ phòng B đang ở cán bộ phòng A (không qua lịch sử của manager) vẫn thuộc phạm vi manager phòng A.
	if err := f.DB.Model(f.OtherB).Update("assignee_id", f.StaffA2.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(visibleIDs(t, f, f.MgrA), f.OtherB.ID) {
		t.Error("manager phòng A không thấy hồ sơ đang ở cán bộ phòng A")
	}
	if slices.Contains(visibleIDs(t, f, f.StaffA1), f.OtherB.ID) {
		t.Error("staff không liên quan thấy hồ sơ của người khác")
	}
}

func TestApplicationScope_ManagerWithoutDepartmentSeesOnlyOwn(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	testutil.RequireOK(t, f.DB.Model(f.Unassigned).Update("assignee_id", f.MgrNoDept.ID))
	if got, want := visibleIDs(t, f, f.MgrNoDept), idsOf(f.Unassigned); !slices.Equal(got, want) {
		t.Errorf("thấy %v, muốn %v", got, want)
	}
}

func TestApplicationRepository_FindInScopeAndDocument(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	repo := repository.NewApplicationRepository(f.DB)
	ctx := context.Background()
	if _, err := repo.FindInScope(ctx, scopeActor(f.StaffA1), f.A1.ID); err != nil {
		t.Errorf("trong phạm vi: %v", err)
	}
	for name, id := range map[string]uint{"ngoài phạm vi": f.OtherB.ID, "đã xóa mềm": f.Deleted.ID, "không có": 999999} {
		if _, err := repo.FindInScope(ctx, scopeActor(f.StaffA1), id); !errors.Is(err, repository.ErrNotFound) {
			t.Errorf("%s: err = %v, muốn ErrNotFound", name, err)
		}
	}
	doc := &models.ApplicationDocument{ApplicationID: f.A1.ID, Kind: models.DocumentSubmission, FileName: "a.pdf",
		StoragePath: "x/a.pdf", MimeType: "application/pdf", SizeBytes: 3}
	testutil.RequireOK(t, f.DB.Create(doc))
	if _, err := repo.FindDocumentInScope(ctx, scopeActor(f.StaffA1), f.A1.ID, doc.ID); err != nil {
		t.Errorf("tài liệu trong phạm vi: %v", err)
	}
	// Ngoài phạm vi, sai hồ sơ đều là ErrNotFound.
	if _, err := repo.FindDocumentInScope(ctx, scopeActor(f.StaffB), f.A1.ID, doc.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("ngoài phạm vi: %v", err)
	}
	if _, err := repo.FindDocumentInScope(ctx, scopeActor(f.StaffA1), f.Returned.ID, doc.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("tài liệu của hồ sơ khác: %v", err)
	}
}
