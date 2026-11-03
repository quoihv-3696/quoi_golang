package services_test

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
)

func TestMyApplicationList_ValidatesStatusAndScopesToCitizen(t *testing.T) {
	f := newMyAppFixture(t)
	ctx := context.Background()
	page := pagination.Page{Page: 1, Size: 20}

	rows, total, err := f.my.List(ctx, f.citizen.ID, "", page)
	if err != nil || total != 1 || len(rows) != 1 || rows[0].Code != f.app.Code || rows[0].StatusName != "Đã tiếp nhận" {
		t.Fatalf("List = %+v, %d, %v", rows, total, err)
	}
	if appErr := wantAppErr(t, listErr(f, "bogus"), 422); appErr.Fields["status"] == "" {
		t.Errorf("fields = %v; muốn lỗi ở status", appErr.Fields)
	}
	if rows, total, _ = f.my.List(ctx, f.citizen.ID, "approved", page); len(rows) != 0 || total != 0 {
		t.Errorf("lọc approved thấy %d hồ sơ", total)
	}
	if _, total, _ = f.my.List(ctx, f.citizen.ID+1000, "", page); total != 0 {
		t.Errorf("công dân khác thấy %d hồ sơ", total)
	}
}

func listErr(f *myAppFixture, status string) error {
	_, _, err := f.my.List(context.Background(), f.citizen.ID, status, pagination.Page{Page: 1, Size: 20})
	return err
}

func TestMyApplicationGet_OtherCitizenAndUnknownCodeAre404(t *testing.T) {
	f := newMyAppFixture(t)
	wantAppErr(t, getErr(f, f.citizen.ID+1000, f.app.Code), 404)
	wantAppErr(t, getErr(f, f.citizen.ID, "HS-00000000-000000"), 404)
	if err := getErr(f, f.citizen.ID, f.app.Code); err != nil {
		t.Fatal(err)
	}
}

func getErr(f *myAppFixture, citizenID uint, code string) error {
	_, err := f.my.Get(context.Background(), citizenID, code)
	return err
}

func TestMyApplicationGet_MapsSnapshotDocumentsAndAllowedActions(t *testing.T) {
	f := newMyAppFixture(t)
	d, err := f.my.Get(context.Background(), f.citizen.ID, f.app.Code)
	if err != nil {
		t.Fatal(err)
	}
	// Bản chụp chỉ có trường đang bật (5 trường), nhãn đúng, form_data không còn old_note.
	if len(d.FormFields) != 5 || d.FormFields[0].Label != "Họ tên" || d.FormData["full_name"] != "Nguyễn Văn An" {
		t.Errorf("form_fields %d, form_data %v", len(d.FormFields), d.FormData)
	}
	if d.Service.Code != "KS" || d.Service.Department.Name != "Phòng TP" || d.Status != "received" || d.StatusName != "Đã tiếp nhận" {
		t.Errorf("detail = %+v", d)
	}
	if len(d.Documents) != 3 || d.Documents[0].Kind != "submission" || d.Documents[0].FieldKey == nil || *d.Documents[0].FieldKey != "ct01" {
		t.Errorf("documents = %+v", d.Documents)
	}
	if d.AllowedActions == nil || len(d.AllowedActions) != 0 {
		t.Errorf("allowed_actions = %#v; muốn [] khi chưa yêu cầu bổ sung", d.AllowedActions)
	}
	f.requireSupplement(t)
	d, _ = f.my.Get(context.Background(), f.citizen.ID, f.app.Code)
	if len(d.AllowedActions) != 1 || d.AllowedActions[0] != "supplement" {
		t.Errorf("allowed_actions = %v; muốn [supplement]", d.AllowedActions)
	}
}

// Dòng thời gian của công dân: giữ mọi mốc theo thứ tự, ghi chú chuyển xử lý nội bộ ẩn, ghi chú yêu cầu bổ sung giữ, và
// không chỗ nào trong JSON lộ tên / email / id cán bộ.
func TestMyApplicationGet_TimelineHidesForwardNoteAndStaffIdentity(t *testing.T) {
	f := newMyAppFixture(t)
	f.requireSupplement(t)
	d, err := f.my.Get(context.Background(), f.citizen.ID, f.app.Code)
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	for _, e := range d.Timeline {
		actions = append(actions, e.Action)
	}
	if got := strings.Join(actions, ","); got != "submit,forward,request_supplement" {
		t.Fatalf("timeline = %s", got)
	}
	if n := d.Timeline[1].Note; n != nil {
		t.Errorf("ghi chú forward = %q; muốn nil", *n)
	}
	if n := d.Timeline[2].Note; n == nil || *n != "Bổ sung bản sao CT01" {
		t.Errorf("ghi chú yêu cầu bổ sung = %v", n)
	}
	if fs, ts := d.Timeline[2].FromStatus, d.Timeline[2].ToStatus; fs == nil || *fs != "processing" || ts == nil || *ts != "supplement_required" {
		t.Errorf("from/to = %v / %v", fs, ts)
	}
	raw, _ := json.Marshal(d)
	for _, leak := range []string{"binh@dvc.local", f.staff.Email, "Cán bộ", "staff_account", "recipient", "giả"} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("JSON chi tiết lộ %q: %s", leak, raw)
		}
	}
}

func TestMyApplicationDocument_OwnerStreamsOthersGet404(t *testing.T) {
	f := newMyAppFixture(t)
	ctx := context.Background()
	var doc models.ApplicationDocument
	if err := f.db.Where("file_name = ?", "ct01.pdf").First(&doc).Error; err != nil {
		t.Fatal(err)
	}

	file, err := f.my.Document(ctx, f.citizen.ID, f.app.Code, doc.ID)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(file.Body)
	_ = file.Body.Close()
	if len(body) != 200 || file.Document.MimeType != "application/pdf" || file.Document.FileName != "ct01.pdf" {
		t.Errorf("tải về %d byte, %+v", len(body), file.Document)
	}
	if _, err := f.my.Document(ctx, f.citizen.ID+1000, f.app.Code, doc.ID); err == nil {
		t.Error("công dân khác tải được tệp")
	} else {
		wantAppErr(t, err, 404)
	}
	_, err = f.my.Document(ctx, f.citizen.ID, f.app.Code, doc.ID+1000)
	wantAppErr(t, err, 404)
	// Tệp mất khỏi kho: 404 thay vì 500.
	for _, p := range f.storedFiles(t) {
		removeFile(t, p)
	}
	_, err = f.my.Document(ctx, f.citizen.ID, f.app.Code, doc.ID)
	wantAppErr(t, err, 404)
}
