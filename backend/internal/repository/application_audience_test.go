package repository_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func inScope(t *testing.T, f *testutil.AdminScope, s *models.StaffAccount, appID uint) bool {
	t.Helper()
	var n int64
	testutil.RequireOK(t, f.DB.Table("applications").Scopes(repository.ApplicationScope(scopeActor(s))).
		Where("applications.id = ?", appID).Count(&n))
	return n > 0
}

// Chiều xuôi (ApplicationScope) và chiều ngược (ApplicationAudience) phải khớp: app ∈ scope(s) ⇔ s ∈ audience(app), với mọi
// cán bộ và mọi hồ sơ của ma trận fixture (gồm hồ sơ xóa mềm, người giữ cùng / khác phòng, người giữ đã xóa mềm, manager
// có / không có phòng).
func TestApplicationAudience_MatchesScope(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	db := f.DB
	mgrB := testutil.Staff(t, db, "mgr-b@dvc.local", models.RoleManager, &f.DeptB.ID)
	gone := testutil.Staff(t, db, "gone@dvc.local", models.RoleStaff, &f.DeptB.ID)
	// Hồ sơ phòng A đang ở cán bộ phòng B đã xóa mềm: manager phòng B vẫn thấy (scope tính cả người giữ đã xóa).
	heldByGone := testutil.Application(t, db, f.SvcA, &gone.ID, false)
	// Hồ sơ phòng B đang ở cán bộ phòng A: manager phòng A thấy.
	testutil.RequireOK(t, db.Model(f.OtherB).Update("assignee_id", f.StaffA2.ID))
	testutil.RequireOK(t, db.Delete(gone))
	// Manager phòng B từng nhận một hồ sơ phòng A (chỉ qua lịch sử).
	testutil.History(t, db, f.A2, &f.StaffA2.ID, &mgrB.ID, models.ActionForward, f.Base.Add(48*time.Hour))

	var staff []models.StaffAccount
	testutil.RequireOK(t, db.Find(&staff)) // GORM bỏ cán bộ đã xóa mềm
	var apps []models.Application
	testutil.RequireOK(t, db.Unscoped().Find(&apps))
	if len(apps) < 9 || len(staff) < 7 {
		t.Fatalf("fixture quá nhỏ: %d hồ sơ, %d cán bộ", len(apps), len(staff))
	}
	repo := repository.NewApplicationRepository(db)
	for _, a := range apps {
		aud, err := repo.ApplicationAudience(context.Background(), a.ID)
		if err != nil {
			t.Fatal(err)
		}
		for i := range staff {
			s := &staff[i]
			if got, want := slices.Contains(aud, s.ID), inScope(t, f, s, a.ID); got != want {
				t.Errorf("hồ sơ %s, %s (%s): audience=%v scope=%v; hai chiều phải khớp", a.Code, s.Email, s.Role, got, want)
			}
		}
	}
	if aud, _ := repo.ApplicationAudience(context.Background(), heldByGone.ID); !slices.Contains(aud, mgrB.ID) {
		t.Errorf("manager phòng B phải thuộc audience của hồ sơ đang ở cán bộ phòng B đã xóa: %v", aud)
	}
}

func TestApplicationAudience_Explicit(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	repo := repository.NewApplicationRepository(f.DB)
	cases := []struct {
		name string
		app  *models.Application
		want []*models.StaffAccount
	}{
		{"A1: super admin, manager phòng, người giữ", f.A1, []*models.StaffAccount{f.Super, f.MgrA, f.StaffA1}},
		{"Moved: người chuyển đi và người nhận, super admin", f.Moved, []*models.StaffAccount{f.Super, f.StaffA1, f.StaffB}},
		{"MgrHeld: người giữ là manager phòng A, staff B đã chuyển", f.MgrHeld, []*models.StaffAccount{f.Super, f.MgrA, f.StaffB}},
		{"hồ sơ xóa mềm: không ai", f.Deleted, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := repo.ApplicationAudience(context.Background(), tc.app.ID)
			if err != nil {
				t.Fatal(err)
			}
			want := make([]uint, len(tc.want))
			for i, s := range tc.want {
				want[i] = s.ID
			}
			slices.Sort(want)
			if !slices.Equal(got, want) && (len(got) > 0 || len(want) > 0) {
				t.Errorf("audience = %v, muốn %v", got, want)
			}
		})
	}
}
