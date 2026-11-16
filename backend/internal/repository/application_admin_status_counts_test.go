package repository_test

import (
	"context"
	"maps"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

var allStatuses = []models.StatusCode{models.StatusReceived, models.StatusProcessing, models.StatusSupplementRequired,
	models.StatusApproved, models.StatusRejected}

// Số theo trạng thái phải khớp phạm vi + tab (hồ sơ đã xóa mềm bị loại) và bằng total của danh sách cùng tab + status,
// vì thẻ số liệu bấm vào mở đúng danh sách đó.
func TestAdminStatusCounts_MatchScopeAndListTotals(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	repo := repository.NewApplicationRepository(f.DB)
	for _, tc := range []struct {
		name string
		who  *models.StaffAccount
		tab  string
		want map[models.StatusCode]int64
	}{
		{"super all", f.Super, repository.TabAll, map[models.StatusCode]int64{models.StatusReceived: 6, models.StatusApproved: 1}},
		{"manager A all", f.MgrA, repository.TabAll, map[models.StatusCode]int64{models.StatusReceived: 4, models.StatusApproved: 1}},
		{"staff A1 holding", f.StaffA1, repository.TabHolding, map[models.StatusCode]int64{models.StatusReceived: 1}},
		{"staff A1 handled", f.StaffA1, repository.TabHandled, map[models.StatusCode]int64{models.StatusReceived: 1, models.StatusApproved: 1}},
		{"staff B holding", f.StaffB, repository.TabHolding, map[models.StatusCode]int64{models.StatusReceived: 2}},
		{"manager không phòng all", f.MgrNoDept, repository.TabAll, map[models.StatusCode]int64{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := repo.AdminStatusCounts(context.Background(), scopeActor(tc.who), repository.AdminApplicationFilter{Tab: tc.tab})
			if err != nil {
				t.Fatal(err)
			}
			if !maps.Equal(got, tc.want) {
				t.Errorf("counts = %v, muốn %v", got, tc.want)
			}
			for _, status := range allStatuses {
				rows := adminList(t, f, tc.who, repository.AdminApplicationFilter{Tab: tc.tab, Status: status})
				if int64(len(rows)) != got[status] {
					t.Errorf("%s: đếm %d, danh sách %d dòng", status, got[status], len(rows))
				}
			}
		})
	}
}
