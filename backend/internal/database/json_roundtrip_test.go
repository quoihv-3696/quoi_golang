package database_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// sameJSON so sánh hai chuỗi JSON theo nội dung, vì jsonb tự chuẩn hóa khoảng trắng và thứ tự khóa.
func sameJSON(t *testing.T, got, want string) bool {
	t.Helper()
	decode := func(s string) any {
		dec := json.NewDecoder(strings.NewReader(s))
		dec.UseNumber()
		var v any
		if err := dec.Decode(&v); err != nil {
			t.Fatalf("chuỗi %q không phải JSON: %v", s, err)
		}
		return v
	}
	return reflect.DeepEqual(decode(got), decode(want))
}

func TestJSON_ColumnsRoundTripThroughGORM(t *testing.T) {
	db := testutil.DB(t)
	dept := models.Department{Code: "JD", Name: "Phòng JSON"}
	createOrFail(t, db, &dept)
	cat := models.ServiceCategory{Code: "JC", Name: "Lĩnh vực JSON"}
	createOrFail(t, db, &cat)
	formFields := `[{"key":"ho_ten","label":"Họ tên","type":"text","required":true},{"key":"so_luong","type":"number","options":[1,2.5,null]}]`
	svc := models.ServiceType{Code: "JS", Name: "Dịch vụ JSON", CategoryID: cat.ID, DepartmentID: dept.ID,
		ProcessingTimeDays: 3, IsActive: true, FormFields: models.JSON(formFields)}
	createOrFail(t, db, &svc)
	citizen := models.Citizen{CitizenIDNumber: "001090000009", PasswordHash: "x", FullName: "Công dân JSON",
		DateOfBirth: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Gender: models.GenderFemale, PermanentAddress: "Hà Nội",
		Phone: "0900000009", Email: "json@test.local", Status: models.AccountActive}
	createOrFail(t, db, &citizen)

	formData := `{"ten":"Nguyễn Văn A","so_dien_thoai":"0900000000","dia_chi":{"tinh":"Hà Nội","ghi_chu":null},"ds":[1,"hai",true]}`
	app := models.Application{Code: "HS-JSON-1", CitizenID: citizen.ID, ServiceTypeID: svc.ID, DepartmentID: dept.ID,
		Status: models.StatusReceived, FormData: models.JSON(formData), SubmittedAt: time.Now()}
	createOrFail(t, db, &app)

	t.Run("form_fields của dịch vụ đọc lại đúng nội dung", func(t *testing.T) {
		var got models.ServiceType
		if err := db.First(&got, svc.ID).Error; err != nil {
			t.Fatal(err)
		}
		if !sameJSON(t, string(got.FormFields), formFields) {
			t.Errorf("form_fields = %s, muốn %s", got.FormFields, formFields)
		}
	})

	t.Run("form_data đọc lại đúng nội dung", func(t *testing.T) {
		var got models.Application
		if err := db.First(&got, app.ID).Error; err != nil {
			t.Fatal(err)
		}
		if !sameJSON(t, string(got.FormData), formData) {
			t.Errorf("form_data = %s, muốn %s", got.FormData, formData)
		}
	})

	t.Run("cột lưu dạng jsonb chứ không phải text", func(t *testing.T) {
		var typ string
		if err := db.Raw(`SELECT jsonb_typeof(form_data) FROM applications WHERE id = ?`, app.ID).Scan(&typ).Error; err != nil {
			t.Fatal(err)
		}
		if typ != "object" {
			t.Errorf("jsonb_typeof(form_data) = %q, muốn object", typ)
		}
	})

	t.Run("form_data nil dùng default {} của cột", func(t *testing.T) {
		empty := models.Application{Code: "HS-JSON-2", CitizenID: citizen.ID, ServiceTypeID: svc.ID, DepartmentID: dept.ID,
			Status: models.StatusReceived, SubmittedAt: time.Now()}
		createOrFail(t, db, &empty)
		var got models.Application
		if err := db.First(&got, empty.ID).Error; err != nil {
			t.Fatal(err)
		}
		if !sameJSON(t, string(got.FormData), `{}`) {
			t.Errorf("form_data = %s, muốn {} từ default", got.FormData)
		}
	})

	t.Run("cập nhật form_data qua GORM được lưu", func(t *testing.T) {
		updated := `{"ten":"Trần Thị B","so":2}`
		if err := db.Model(&models.Application{}).Where("id = ?", app.ID).Update("form_data", models.JSON(updated)).Error; err != nil {
			t.Fatal(err)
		}
		var got models.Application
		if err := db.First(&got, app.ID).Error; err != nil {
			t.Fatal(err)
		}
		if !sameJSON(t, string(got.FormData), updated) {
			t.Errorf("form_data sau cập nhật = %s, muốn %s", got.FormData, updated)
		}
	})

	t.Run("JSON hỏng bị chặn trước khi xuống DB", func(t *testing.T) {
		bad := models.Application{Code: "HS-JSON-3", CitizenID: citizen.ID, ServiceTypeID: svc.ID, DepartmentID: dept.ID,
			Status: models.StatusReceived, FormData: models.JSON(`{bad`), SubmittedAt: time.Now()}
		err := db.Create(&bad).Error
		if err == nil || !strings.Contains(err.Error(), "không hợp lệ") {
			t.Fatalf("Create với JSON hỏng: err = %v, muốn lỗi 'không hợp lệ'", err)
		}
		var n int64
		if err := db.Model(&models.Application{}).Where("code = ?", "HS-JSON-3").Count(&n).Error; err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("JSON hỏng vẫn ghi được %d dòng", n)
		}
	})
}
