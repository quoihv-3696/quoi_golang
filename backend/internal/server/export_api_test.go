package server_test

import (
	"encoding/csv"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/csvio"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

const exportPath = "/api/admin/export/"

// csvBody kiểm BOM rồi đọc thân CSV thành bảng (dòng đầu là header).
func csvBody(t *testing.T, res testutil.Response) [][]string {
	t.Helper()
	if res.Status != http.StatusOK {
		t.Fatalf("export: %d %s", res.Status, res.Body)
	}
	if !strings.HasPrefix(res.Body, csvio.BOM) {
		t.Fatalf("thiếu BOM: %q", res.Body[:min(20, len(res.Body))])
	}
	recs, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(res.Body, csvio.BOM))).ReadAll()
	if err != nil {
		t.Fatalf("CSV sai: %v\n%s", err, res.Body)
	}
	return recs
}

func column(t *testing.T, recs [][]string, name string) []string {
	t.Helper()
	i := slices.Index(recs[0], name)
	if i < 0 {
		t.Fatalf("không có cột %s trong %v", name, recs[0])
	}
	out := make([]string, 0, len(recs)-1)
	for _, r := range recs[1:] {
		out = append(out, r[i])
	}
	return out
}

func TestExportAPI_PermissionsAndHeaders(t *testing.T) {
	a := newAdminAppAPI(t)
	for _, name := range []string{"citizens", "staff", "departments", "service-types"} {
		if res := a.get(t, a.MgrA, exportPath+name+".csv"); res.Status != http.StatusForbidden {
			t.Errorf("manager %s = %d; muốn 403", name, res.Status)
		}
	}
	if res := a.get(t, a.StaffA1, exportPath+"applications.csv"); res.Status != http.StatusForbidden {
		t.Errorf("staff applications = %d; muốn 403", res.Status)
	}
	if res := testutil.Do(t, a.e, http.MethodGet, exportPath+"applications.csv"); res.Status != http.StatusUnauthorized {
		t.Errorf("không đăng nhập = %d; muốn 401", res.Status)
	}
	res := a.get(t, a.MgrA, exportPath+"applications.csv")
	csvBody(t, res)
	if ct := res.Header.Get("Content-Type"); ct != "text/csv; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
	today := time.Now().In(models.VietnamTime).Format("20060102")
	cd := res.Header.Get("Content-Disposition")
	if !regexp.MustCompile(`^attachment; filename="applications-` + today + `\.csv"`).MatchString(cd) {
		t.Errorf("Content-Disposition = %q", cd)
	}
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", res.Header.Get("Cache-Control"))
	}
}

func TestExportAPI_ApplicationsScopeAndFilters(t *testing.T) {
	a := newAdminAppAPI(t)
	all := column(t, csvBody(t, a.get(t, a.Super, exportPath+"applications.csv")), "code")
	if len(all) != 7 || slices.Contains(all, a.Deleted.Code) {
		t.Errorf("super admin: %v (hồ sơ xóa mềm %s)", all, a.Deleted.Code)
	}
	// Manager phòng A: đúng các hồ sơ danh sách tab=all trả về, không có hồ sơ phòng khác.
	mgr := column(t, csvBody(t, a.get(t, a.MgrA, exportPath+"applications.csv?tab=all")), "code")
	listed := codes(t, a.get(t, a.MgrA, adminAppsPath+"?tab=all&size=100"))
	if !slices.Equal(slices.Sorted(slices.Values(mgr)), slices.Sorted(slices.Values(listed))) || slices.Contains(mgr, a.OtherB.Code) {
		t.Errorf("manager export %v; danh sách %v", mgr, listed)
	}
	// Tab mặc định của manager là holding (hồ sơ mình đang giữ): MgrHeld.
	if def := column(t, csvBody(t, a.get(t, a.MgrA, exportPath+"applications.csv")), "code"); !slices.Equal(def, []string{a.MgrHeld.Code}) {
		t.Errorf("tab mặc định manager: %v", def)
	}
	approved := column(t, csvBody(t, a.get(t, a.Super, exportPath+"applications.csv?status=approved")), "code")
	if !slices.Equal(approved, []string{a.Returned.Code}) {
		t.Errorf("status=approved: %v", approved)
	}
	svcB := column(t, csvBody(t, a.get(t, a.Super, exportPath+"applications.csv?service_type_id="+itoa(a.SvcB.ID))), "code")
	if len(svcB) != 3 { // Moved, OtherB, MgrHeld
		t.Errorf("dịch vụ B: %v", svcB)
	}
}

func TestExportAPI_InvalidFilterIsJSON422(t *testing.T) {
	a := newAdminAppAPI(t)
	for _, q := range []string{"status=bay", "tab=khac", "from=05-10-2026", "service_type_id=abc"} {
		res := a.get(t, a.Super, exportPath+"applications.csv?"+q)
		if res.Status != http.StatusUnprocessableEntity || !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") ||
			strings.HasPrefix(res.Body, csvio.BOM) || res.Header.Get("Content-Disposition") != "" {
			t.Errorf("%s: %d %q", q, res.Status, res.Body)
		}
	}
	var logs int64
	a.db.Model(&models.ActivityLog{}).Where("action = ?", models.ActionApplicationExport).Count(&logs)
	if logs != 0 {
		t.Errorf("bộ lọc sai không được ghi log, có %d", logs)
	}
}

func TestExportAPI_ExcelTextAndInjection(t *testing.T) {
	a := newAdminAppAPI(t)
	c := &models.Citizen{CitizenIDNumber: "012345678901", PasswordHash: "x", FullName: "=cmd|' /C calc'!A0", Phone: "0987654321",
		DateOfBirth: time.Date(1991, 2, 3, 0, 0, 0, 0, time.UTC), Gender: models.GenderOther, PermanentAddress: "+Hà Nội",
		Email: "inject@example.com", Status: models.AccountLocked}
	if err := a.db.Create(c).Error; err != nil {
		t.Fatal(err)
	}
	recs := csvBody(t, a.get(t, a.Super, exportPath+"citizens.csv"))
	i := slices.Index(column(t, recs, "email"), "inject@example.com")
	if i < 0 {
		t.Fatalf("không thấy công dân thử: %v", recs)
	}
	row := recs[i+1]
	get := func(col string) string { return row[slices.Index(recs[0], col)] }
	want := map[string]string{"citizen_id_number": `="012345678901"`, "phone": `="0987654321"`, "full_name": "'=cmd|' /C calc'!A0",
		"permanent_address": "'+Hà Nội", "date_of_birth": `="1991-02-03"`, "gender": "other", "status": "locked", "submitted_count": "0"}
	for col, w := range want {
		if got := get(col); got != w {
			t.Errorf("%s = %q; muốn %q", col, got, w)
		}
	}
	if !regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}$`).MatchString(get("created_at")) {
		t.Errorf("created_at = %q", get("created_at"))
	}
	// Hồ sơ xuất cũng bọc CCCD người nộp bắt đầu bằng 0.
	for _, id := range column(t, csvBody(t, a.get(t, a.Super, exportPath+"applications.csv")), "citizen_id_number") {
		if !strings.HasPrefix(id, `="0019`) {
			t.Errorf("citizen_id_number hồ sơ = %q", id)
		}
	}
}

func TestExportAPI_CatalogsSkipSoftDeletedAndIncludeSuperAdmin(t *testing.T) {
	a := newAdminAppAPI(t)
	removed := testutil.Staff(t, a.db, "gone@dvc.local", models.RoleStaff, &a.DeptA.ID)
	goneDept := testutil.Department(t, a.db, "GONE")
	goneSvc := testutil.ServiceType(t, a.db, "GONESVC", a.DeptA.ID)
	for _, v := range []any{removed, goneDept, goneSvc} {
		if err := a.db.Delete(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	staff := csvBody(t, a.get(t, a.Super, exportPath+"staff.csv"))
	emails := column(t, staff, "email")
	if slices.Contains(emails, "gone@dvc.local") || !slices.Contains(emails, a.Super.Email) || len(emails) != 6 {
		t.Errorf("staff: %v", emails)
	}
	if i := slices.Index(emails, a.Super.Email); column(t, staff, "department_code")[i] != "" || column(t, staff, "role")[i] != "super_admin" {
		t.Errorf("super admin trong staff.csv: %v", staff[i+1])
	}
	depts := column(t, csvBody(t, a.get(t, a.Super, exportPath+"departments.csv")), "code")
	if slices.Contains(depts, "GONE") || len(depts) != 2 {
		t.Errorf("departments: %v", depts)
	}
	svcs := csvBody(t, a.get(t, a.Super, exportPath+"service-types.csv"))
	if codes := column(t, svcs, "code"); slices.Contains(codes, "GONESVC") || len(codes) != 2 || slices.Contains(svcs[0], "form_fields") {
		t.Errorf("service-types: %v", svcs)
	}
}

func TestExportAPI_WritesExactlyOneActivityLog(t *testing.T) {
	a := newAdminAppAPI(t)
	csvBody(t, a.get(t, a.Super, exportPath+"applications.csv?tab=all&status=approved"))
	csvBody(t, a.get(t, a.Super, exportPath+"citizens.csv"))
	var logs []models.ActivityLog
	if err := a.db.Where("action IN ?", []string{models.ActionApplicationExport, models.ActionCitizenExport}).
		Order("id").Find(&logs).Error; err != nil {
		t.Fatal(err)
	}
	if len(logs) != 2 {
		t.Fatalf("%d dòng log; muốn 2", len(logs))
	}
	if logs[0].Action != models.ActionApplicationExport || logs[0].Description != "Xuất CSV hồ sơ (tab=all, status=approved): 1 dòng" ||
		logs[0].ActorID == nil || *logs[0].ActorID != a.Super.ID {
		t.Errorf("log hồ sơ: %+v", logs[0])
	}
	if logs[1].Action != models.ActionCitizenExport || !strings.HasPrefix(logs[1].Description, "Xuất CSV công dân: ") ||
		!strings.HasSuffix(logs[1].Description, " dòng") {
		t.Errorf("log công dân: %+v", logs[1])
	}
}
