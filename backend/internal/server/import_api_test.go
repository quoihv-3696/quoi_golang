package server_test

import (
	"bytes"
	"encoding/csv"
	"net/http"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/csvio"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/server"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

const importAPIPassword = "Mat-khau-tam-123"

type importAPI struct {
	authServer
	admin testutil.Option
}

func newImportAPI(t *testing.T) importAPI {
	t.Helper()
	s := newAuthServer(t, nil, func(d *server.Deps) { d.DefaultUserPassword = importAPIPassword })
	createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	return importAPI{authServer: s, admin: testutil.WithBearer(s.staffToken(t, "admin@dvc.local"))}
}

func (a importAPI) post(t *testing.T, entity string, content []byte, opt ...testutil.Option) testutil.Response {
	t.Helper()
	opts := append([]testutil.Option{a.admin, testutil.WithMultipart(t, nil,
		testutil.MultipartFile{Field: "file", FileName: entity + ".csv", Content: content})}, opt...)
	return testutil.Do(t, a.e, http.MethodPost, "/api/admin/import/"+entity, opts...)
}

func importErrorBody(t *testing.T, res testutil.Response) map[string]any {
	t.Helper()
	body, ok := res.JSON["error"].(map[string]any)
	if !ok {
		t.Fatalf("thiếu error trong %s", res.Body)
	}
	return body
}

func TestImportAPI_OnlySuperAdmin(t *testing.T) {
	a := newImportAPI(t)
	createStaff(t, a.db, "manager@dvc.local", models.RoleManager, nil)
	manager := testutil.WithBearer(a.staffToken(t, "manager@dvc.local"))
	content := []byte("code,name,address\nTP,Phòng,\n")
	// manager đặt sau a.admin nên ghi đè Authorization: đây là request của manager.
	if res := a.post(t, dto.EntityDepartments, content, manager); res.Status != http.StatusForbidden {
		t.Errorf("manager POST import = %d; muốn 403", res.Status)
	}
	if res := testutil.Do(t, a.e, http.MethodGet, "/api/admin/import/staff/template", manager); res.Status != http.StatusForbidden {
		t.Errorf("manager GET template = %d; muốn 403", res.Status)
	}
	res := testutil.Do(t, a.e, http.MethodPost, "/api/admin/import/departments")
	if res.Status != http.StatusUnauthorized {
		t.Errorf("không token = %d; muốn 401", res.Status)
	}
	var n int64
	if a.db.Model(&models.Department{}).Where("code = ?", "TP").Count(&n); n != 0 {
		t.Error("manager không được tạo phòng ban qua import")
	}
}

func TestImportAPI_TooLargeBody(t *testing.T) {
	a := newImportAPI(t)
	huge := bytes.Repeat([]byte("a"), dto.MaxImportBytes+(2<<20))
	if res := a.post(t, dto.EntityDepartments, huge); res.Status != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d %.100s; muốn 413", res.Status, res.Body)
	}
}

func TestImportAPI_RowErrorsShape(t *testing.T) {
	a := newImportAPI(t)
	res := a.post(t, dto.EntityDepartments, []byte("code,name,address\nTP,Phòng A,\nsai ma,,\n"))
	if res.Status != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d %s", res.Status, res.Body)
	}
	body := importErrorBody(t, res)
	rows, _ := body["rows"].([]any)
	if body["code"] != "import_invalid" || body["message"] != "File có 2 lỗi" || len(rows) != 2 {
		t.Fatalf("error = %+v", body)
	}
	first := rows[0].(map[string]any)
	if first["row"] != float64(3) || first["column"] != "code" || first["message"] == "" {
		t.Errorf("rows[0] = %+v", first)
	}
}

func TestImportAPI_FileProblemsAreFieldsFile(t *testing.T) {
	a := newImportAPI(t)
	cases := map[string]testutil.Response{
		"thiếu ô file": testutil.Do(t, a.e, http.MethodPost, "/api/admin/import/departments", a.admin,
			testutil.WithMultipart(t, map[string]string{"khac": "x"})),
		"sai header": a.post(t, dto.EntityDepartments, []byte("a,b\n1,2\n")),
		"chỉ header": a.post(t, dto.EntityDepartments, []byte(csvio.BOM+"code,name,address\n")),
	}
	for name, res := range cases {
		fields, _ := importErrorBody(t, res)["fields"].(map[string]any)
		if res.Status != http.StatusUnprocessableEntity || fields["file"] == nil {
			t.Errorf("%s: %d %s; muốn 422 fields.file", name, res.Status, res.Body)
		}
	}
	if res := testutil.Do(t, a.e, http.MethodPost, "/api/admin/import/khong-co", a.admin); res.Status != http.StatusNotFound {
		t.Errorf("entity lạ = %d; muốn 404", res.Status)
	}
}

func TestImportAPI_Template(t *testing.T) {
	a := newImportAPI(t)
	want := map[string][]string{dto.EntityCitizens: dto.CitizenCSVColumns, dto.EntityStaff: dto.StaffCSVColumns,
		dto.EntityDepartments: dto.DepartmentCSVColumns, dto.EntityServiceTypes: dto.ServiceTypeCSVColumns}
	for entity, cols := range want {
		res := testutil.Do(t, a.e, http.MethodGet, "/api/admin/import/"+entity+"/template", a.admin)
		if res.Status != http.StatusOK || res.Header.Get("Content-Type") != "text/csv; charset=utf-8" {
			t.Fatalf("%s: %d %q", entity, res.Status, res.Header.Get("Content-Type"))
		}
		if cd := res.Header.Get("Content-Disposition"); !strings.Contains(cd, `filename="`+entity+`-template.csv"`) {
			t.Errorf("%s: Content-Disposition = %q", entity, cd)
		}
		if res.Body != csvio.BOM+strings.Join(cols, ",")+"\n" {
			t.Errorf("%s: body = %q", entity, res.Body)
		}
	}
}

func TestImportAPI_SuccessWritesOneActivityLog(t *testing.T) {
	a := newImportAPI(t)
	res := a.post(t, dto.EntityDepartments, []byte(csvio.BOM+"code;name;address\nTP;Phòng A;\nKT;Phòng B;12 Lê Lợi\n"))
	if res.Status != http.StatusOK || res.JSON["imported"] != float64(2) {
		t.Fatalf("status = %d %s", res.Status, res.Body)
	}
	var logs []models.ActivityLog
	a.db.Where("action = ?", models.ActionDepartmentImport).Find(&logs)
	if len(logs) != 1 || logs[0].Description != "Nhập CSV 2 phòng ban" || logs[0].ActorType == nil || *logs[0].ActorType != models.ActorStaff {
		t.Errorf("logs = %+v", logs)
	}
	// Cùng entity_type với export phòng ban: lọc nhật ký theo đối tượng thấy cả import.
	if len(logs) == 1 && (logs[0].EntityType == nil || *logs[0].EntityType != models.EntityDepartment) {
		t.Errorf("entity_type = %v; muốn %q", logs[0].EntityType, models.EntityDepartment)
	}
}

// exportCSV dựng file đúng định dạng export: BOM, cột import rồi cột chỉ đọc, ô số bọc ="…", ô công thức thêm '.
func exportCSV(t *testing.T, header []string, records ...[]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	buf.WriteString(csvio.BOM)
	w := csv.NewWriter(&buf)
	if err := w.Write(header); err != nil {
		t.Fatal(err)
	}
	for _, r := range records {
		for i, cell := range r {
			r[i] = csvio.ExcelText(csvio.Sanitize(cell))
		}
		if err := w.Write(r); err != nil {
			t.Fatal(err)
		}
	}
	w.Flush()
	return buf.Bytes()
}

func TestImportAPI_RoundTripOfExportFormat(t *testing.T) {
	a := newImportAPI(t)
	cat := models.ServiceCategory{Code: "HT", Name: "Hộ tịch"}
	a.db.Create(&cat)
	steps := []struct {
		entity string
		file   []byte
	}{
		{dto.EntityCitizens, exportCSV(t, append(append([]string{}, dto.CitizenCSVColumns...), "status", "created_at"),
			[]string{"001090000123", "=Nguyễn Văn An", "1990-05-20", "male", "0912345678", "an@example.com", "Hà Nội", "", "active", "2026-01-02 10:00:00"})},
		{dto.EntityDepartments, exportCSV(t, append(append([]string{}, dto.DepartmentCSVColumns...), "leader_email", "staff_count"),
			[]string{"101", "Phòng Tư pháp", "12 Lê Lợi", "", "0"})},
		{dto.EntityStaff, exportCSV(t, append(append([]string{}, dto.StaffCSVColumns...), "status", "created_at"),
			[]string{"nam@dvc.local", "Lê Nam", "0987654321", "", "staff", "101", "active", "2026-01-02 10:00:00"})},
		{dto.EntityServiceTypes, exportCSV(t, append(append([]string{}, dto.ServiceTypeCSVColumns...), "is_active"),
			[]string{"DV-1", "Khai sinh", "HT", "101", "5", "20000", "", "", "true"})},
	}
	for _, step := range steps {
		if res := a.post(t, step.entity, step.file); res.Status != http.StatusOK || res.JSON["imported"] != float64(1) {
			t.Fatalf("%s: %d %s", step.entity, res.Status, res.Body)
		}
	}
	var citizen models.Citizen
	a.db.Take(&citizen)
	if citizen.CitizenIDNumber != "001090000123" || citizen.FullName != "=Nguyễn Văn An" || citizen.Phone != "0912345678" {
		t.Errorf("citizen = %+v", citizen)
	}
	var staff models.StaffAccount
	a.db.Where("email = ?", "nam@dvc.local").Take(&staff)
	var dept models.Department
	a.db.Where("code = ?", "101").Take(&dept)
	if staff.DepartmentID == nil || *staff.DepartmentID != dept.ID || staff.Phone == nil || *staff.Phone != "0987654321" {
		t.Errorf("staff = %+v, dept = %+v", staff, dept)
	}
}
