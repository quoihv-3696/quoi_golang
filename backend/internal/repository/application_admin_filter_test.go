package repository_test

import (
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestAdminList_Filters(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	setCitizen := func(a *models.Application, name, email, cccd string) {
		testutil.RequireOK(t, f.DB.Model(&models.Citizen{}).Where("id = ?", a.CitizenID).Updates(map[string]any{"full_name": name, "email": email, "citizen_id_number": cccd}))
	}
	setCitizen(f.A1, "Nguyễn Văn Ân", "an@example.com", "001090000111")
	setCitizen(f.A2, "Trần Thị 100%", "tran_b@example.com", "001090000222")
	testutil.RequireOK(t, f.DB.Model(f.A2).Update("status", models.StatusProcessing))

	all := func(filter repository.AdminApplicationFilter) []repository.AdminApplicationRow {
		filter.Tab = repository.TabAll
		return adminList(t, f, f.Super, filter)
	}
	cases := []struct {
		name   string
		filter repository.AdminApplicationFilter
		want   []*models.Application
	}{
		{"status", repository.AdminApplicationFilter{Status: models.StatusProcessing}, []*models.Application{f.A2}},
		{"service", repository.AdminApplicationFilter{ServiceTypeID: f.SvcB.ID}, []*models.Application{f.MgrHeld, f.OtherB, f.Moved}},
		{"assignee", repository.AdminApplicationFilter{AssigneeID: f.StaffA1.ID}, []*models.Application{f.Returned, f.A1}},
		{"citizen_q không dấu, hoa thường", repository.AdminApplicationFilter{CitizenQ: "nguyen van an"}, []*models.Application{f.A1}},
		{"citizen_q email", repository.AdminApplicationFilter{CitizenQ: "TRAN_B@"}, []*models.Application{f.A2}},
		{"citizen_q CCCD", repository.AdminApplicationFilter{CitizenQ: "0010900001"}, []*models.Application{f.A1}},
		{"citizen_q ký tự % là chữ thường", repository.AdminApplicationFilter{CitizenQ: "100%"}, []*models.Application{f.A2}},
		{"citizen_q % không là wildcard", repository.AdminApplicationFilter{CitizenQ: "%"}, []*models.Application{f.A2}},
		{"citizen_q _ không là wildcard", repository.AdminApplicationFilter{CitizenQ: "tran_b"}, []*models.Application{f.A2}},
		{"kết hợp", repository.AdminApplicationFilter{ServiceTypeID: f.SvcA.ID, Status: models.StatusProcessing, AssigneeID: f.StaffA2.ID},
			[]*models.Application{f.A2}},
		{"kết hợp không khớp", repository.AdminApplicationFilter{ServiceTypeID: f.SvcB.ID, Status: models.StatusProcessing}, nil},
	}
	for _, tc := range cases {
		wantOrder(t, tc.name, all(tc.filter), tc.want...)
	}
}

// from / to là ngày giờ Việt Nam (UTC+7): 16:59:59 UTC vẫn là ngày 1, 17:00:00 UTC đã sang ngày 2.
func TestAdminList_VietnamDateBoundaries(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	endOfDay1 := time.Date(2026, 10, 1, 16, 59, 59, 0, time.UTC)
	startOfDay2 := time.Date(2026, 10, 1, 17, 0, 0, 0, time.UTC)
	testutil.RequireOK(t, f.DB.Model(f.A1).Update("submitted_at", endOfDay1))
	testutil.RequireOK(t, f.DB.Model(f.A2).Update("submitted_at", startOfDay2))
	day := func(d int) *time.Time {
		v := time.Date(2026, 10, d, 0, 0, 0, 0, models.VietnamTime)
		return &v
	}
	next := func(d int) *time.Time {
		v := day(d).AddDate(0, 0, 1)
		return &v
	}
	both := func(from, toBefore *time.Time) []repository.AdminApplicationRow {
		return adminList(t, f, f.Super, repository.AdminApplicationFilter{Tab: repository.TabAll, FromAt: from, ToBefore: toBefore, ServiceTypeID: f.SvcA.ID})
	}
	hasBoth := func(rows []repository.AdminApplicationRow) (a1, a2 bool) {
		for _, r := range rows {
			a1, a2 = a1 || r.ID == f.A1.ID, a2 || r.ID == f.A2.ID
		}
		return
	}
	if a1, a2 := hasBoth(both(day(1), next(1))); !a1 || a2 {
		t.Errorf("ngày 1: A1=%v A2=%v, muốn A1 chứ không A2", a1, a2)
	}
	if a1, a2 := hasBoth(both(day(2), next(2))); a1 || !a2 {
		t.Errorf("ngày 2: A1=%v A2=%v, muốn A2 chứ không A1", a1, a2)
	}
	if a1, a2 := hasBoth(both(day(1), next(2))); !a1 || !a2 {
		t.Errorf("ngày 1-2: A1=%v A2=%v, muốn cả hai", a1, a2)
	}
	if a1, a2 := hasBoth(both(day(3), nil)); a1 || a2 {
		t.Errorf("từ ngày 3: A1=%v A2=%v, muốn không có", a1, a2)
	}
}
