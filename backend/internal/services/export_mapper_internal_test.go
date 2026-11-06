package services

import (
	"slices"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/csvio"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

func vnTime(y int, m time.Month, d, h, min int) time.Time {
	return time.Date(y, m, d, h, min, 0, 0, vietnamTime)
}

func TestProcessingDays_CalendarDaysInVietnam(t *testing.T) {
	sub := vnTime(2026, 10, 5, 23, 30)
	cases := []struct {
		name    string
		decided *time.Time
		want    string
	}{
		{"chưa quyết định", nil, ""},
		{"cùng ngày", ptr(vnTime(2026, 10, 5, 23, 59)), "0"},
		{"qua nửa đêm 40 phút", ptr(vnTime(2026, 10, 6, 0, 10)), "1"},
		{"gần đủ 24 giờ nhưng khác ngày", ptr(vnTime(2026, 10, 6, 23, 0)), "1"},
		{"ba ngày", ptr(vnTime(2026, 10, 8, 8, 0)), "3"},
		{"qua tháng", ptr(vnTime(2026, 11, 2, 1, 0)), "28"},
	}
	for _, tc := range cases {
		if got := processingDays(sub, tc.decided); got != tc.want {
			t.Errorf("%s: %q; muốn %q", tc.name, got, tc.want)
		}
	}
}

// Mốc UTC khác ngày với giờ Việt Nam: 17:30 UTC ngày 5 đã là 00:30 ngày 6 ở Việt Nam.
func TestProcessingDays_UsesVietnamDayNotUTC(t *testing.T) {
	sub := time.Date(2026, 10, 5, 16, 59, 0, 0, time.UTC) // 23:59 ngày 5 giờ VN
	dec := time.Date(2026, 10, 5, 17, 1, 0, 0, time.UTC)  // 00:01 ngày 6 giờ VN
	if got := processingDays(sub, &dec); got != "1" {
		t.Errorf("= %q; muốn 1", got)
	}
	sameUTCDayDifferentVN := time.Date(2026, 10, 5, 20, 0, 0, 0, time.UTC)
	if got := processingDays(sub, &sameUTCDayDifferentVN); got != "1" {
		t.Errorf("= %q; muốn 1", got)
	}
}

func ptr[T any](v T) *T { return &v }

func TestFmtExportTime_VietnamLayout(t *testing.T) {
	u := time.Date(2026, 10, 5, 17, 5, 59, 0, time.UTC)
	if got := fmtExportTime(&u); got != "2026-10-06 00:05" {
		t.Errorf("= %q", got)
	}
	if fmtExportTime(nil) != "" || fmtExportTime(&time.Time{}) != "" {
		t.Error("nil / zero phải là rỗng")
	}
}

func TestExportColumns_TextFlagsAndOrder(t *testing.T) {
	wantText := map[string]bool{"citizen_id_number": true, "phone": true, "date_of_birth": true, "code": true,
		"category_code": true, "department_code": true, "service_type_code": true}
	var all []csvio.Column
	for _, cols := range [][]csvio.Column{citizenExportCols, staffExportCols, deptExportCols, serviceExportCols, appExportCols} {
		all = append(all, cols...)
	}
	for _, c := range all {
		if c.Text != wantText[c.Name] {
			t.Errorf("cột %s: Text = %v", c.Name, c.Text)
		}
	}
	got := colNames(citizenExportCols)
	if !slices.Equal(got[:len(dto.CitizenCSVColumns)], dto.CitizenCSVColumns) ||
		!slices.Equal(got[len(got)-3:], []string{"status", "submitted_count", "created_at"}) {
		t.Errorf("citizens: %v", got)
	}
}

func colNames(cols []csvio.Column) []string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = c.Name
	}
	return out
}

func TestExportRows_Formatting(t *testing.T) {
	created := time.Date(2026, 10, 5, 17, 0, 0, 0, time.UTC)
	got := citizenExportRow(repository.CitizenExportRow{CitizenIDNumber: "001090000123", FullName: "A", Gender: "male",
		DateOfBirth: time.Date(1990, 3, 7, 0, 0, 0, 0, time.UTC), Status: "active", SubmittedCount: 4, CreatedAt: &created})
	want := []string{"001090000123", "A", "1990-03-07", "male", "", "", "", "", "active", "4", "2026-10-06 00:00"}
	if !slices.Equal(got, want) {
		t.Errorf("citizen: %q; muốn %q", got, want)
	}
	if len(got) != len(citizenExportCols) {
		t.Errorf("citizen: %d ô, %d cột", len(got), len(citizenExportCols))
	}
	svc := serviceTypeExportRow(repository.ServiceTypeExportRow{Code: "S", IsActive: false, Fee: 50000, ProcessingTimeDays: 3})
	if svc[8] != "false" || svc[5] != "50000" || len(svc) != len(serviceExportCols) {
		t.Errorf("service: %q", svc)
	}
	if n := len(applicationExportRow(repository.ApplicationExportRow{})); n != len(appExportCols) {
		t.Errorf("application: %d ô, %d cột", n, len(appExportCols))
	}
	if n := len(staffExportRow(repository.StaffExportRow{})); n != len(staffExportCols) {
		t.Errorf("staff: %d ô, %d cột", n, len(staffExportCols))
	}
	if n := len(departmentExportRow(repository.DepartmentExportRow{})); n != len(deptExportCols) {
		t.Errorf("department: %d ô, %d cột", n, len(deptExportCols))
	}
}
