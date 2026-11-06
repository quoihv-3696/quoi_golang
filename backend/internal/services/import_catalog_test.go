package services_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestImportDepartments_ValidAndNoLeader(t *testing.T) {
	f := newImportFixture(t)
	n, err := f.run(dto.EntityDepartments, deptHeader+"TP,Phòng Tư pháp,12 Lê Lợi\nkt,Phòng Kinh tế,\n")
	if err != nil || n != 2 {
		t.Fatalf("Import = %d, %v", n, err)
	}
	var got []models.Department
	f.db.Order("id").Find(&got)
	if got[0].Address == nil || *got[0].Address != "12 Lê Lợi" || got[1].Address != nil || got[0].LeaderID != nil || got[1].LeaderID != nil {
		t.Errorf("departments = %+v", got)
	}
	if countRows(t, f.db, &models.ActivityLog{}) != 1 {
		t.Error("phải có đúng một activity log cho cả file")
	}
}

func TestImportDepartments_Errors(t *testing.T) {
	f := newImportFixture(t)
	testutil.Department(t, f.db, "Da-Co")
	gone := testutil.Department(t, f.db, "Da-Xoa")
	f.db.Delete(gone)
	content := deptHeader + "TP,Phòng A,\ntp,Phòng B,\nsai ma,Phòng C,\nda-co,Phòng D,\nDA-XOA,Phòng E,\nOK,,\n"
	_, err := f.run(dto.EntityDepartments, content)
	rows := wantImportRows(t, err, 4)
	wantRowError(t, rows, 3, "code", "trùng với dòng 2")
	wantRowError(t, rows, 4, "code", "tối đa 50 ký tự")
	wantRowError(t, rows, 5, "code", "Mã phòng ban đã được dùng")
	wantRowError(t, rows, 7, "name", "không được để trống")
	if countRows(t, f.db, &models.Department{}) != 2 {
		t.Error("không được tạo phòng ban nào khi file có lỗi")
	}
}

type serviceRefs struct{ dept, category string }

func newServiceRefs(t *testing.T, f importFixture) serviceRefs {
	t.Helper()
	dept := testutil.Department(t, f.db, "TP")
	cat := models.ServiceCategory{Code: "HT", Name: "Hộ tịch"}
	if err := f.db.Create(&cat).Error; err != nil {
		t.Fatal(err)
	}
	return serviceRefs{dept: dept.Code, category: cat.Code}
}

func TestImportServiceTypes_ValidAreInactiveWithEmptyForm(t *testing.T) {
	f := newImportFixture(t)
	refs := newServiceRefs(t, f)
	content := serviceHeader +
		fmt.Sprintf("DK-KS,Đăng ký khai sinh,%s,%s,5,\"20,000\",Mô tả,\n", strings.ToLower(refs.category), refs.dept)
	content = strings.Replace(content, `"20,000"`, "20000", 1)
	content += fmt.Sprintf("DK-KT,Đăng ký kết hôn,%s,%s,7,0,,Mang theo CCCD\n", refs.category, strings.ToLower(refs.dept))
	n, err := f.run(dto.EntityServiceTypes, content)
	if err != nil || n != 2 {
		t.Fatalf("Import = %d, %v", n, err)
	}
	var got []models.ServiceType
	f.db.Order("id").Find(&got)
	if got[0].IsActive || got[1].IsActive || string(got[0].FormFields) != "[]" || got[0].Fee != 20000 ||
		got[1].Requirements == nil || got[0].Description == nil || got[0].Requirements != nil {
		t.Errorf("services = %+v", got)
	}
}

func TestImportServiceTypes_ReferenceAndFieldErrors(t *testing.T) {
	f := newImportFixture(t)
	refs := newServiceRefs(t, f)
	gone := models.ServiceCategory{Code: "XOA", Name: "Đã xóa"}
	f.db.Create(&gone)
	f.db.Delete(&gone)
	existing := testutil.ServiceType(t, f.db, "Da-Co", 1)
	content := serviceHeader +
		fmt.Sprintf("A1,Dịch vụ 1,khong-co,%s,5,0,,\n", refs.dept) +
		fmt.Sprintf("A2,Dịch vụ 2,xoa,%s,5,0,,\n", refs.dept) +
		fmt.Sprintf("A3,Dịch vụ 3,%s,khong-co,5,0,,\n", refs.category) +
		fmt.Sprintf("A4,Dịch vụ 4,%s,%s,abc,xyz,,\n", refs.category, refs.dept) +
		fmt.Sprintf("A5,Dịch vụ 5,%s,%s,999,-1,,\n", refs.category, refs.dept) +
		fmt.Sprintf("%s,Dịch vụ 6,%s,%s,5,0,,\n", strings.ToUpper(existing.Code), refs.category, refs.dept) +
		fmt.Sprintf("A7,Dịch vụ 7,%s,%s,5,0,,\n", refs.category, refs.dept) +
		fmt.Sprintf("a7,Dịch vụ 8,%s,%s,5,0,,\n", refs.category, refs.dept) +
		fmt.Sprintf("A9,Dịch vụ 9,,%s,5,0,,\n", refs.dept)
	_, err := f.run(dto.EntityServiceTypes, content)
	rows := wantImportRows(t, err, 10)
	wantRowError(t, rows, 2, "category_code", "không tồn tại")
	wantRowError(t, rows, 3, "category_code", "không tồn tại")
	wantRowError(t, rows, 4, "department_code", "không tồn tại")
	wantRowError(t, rows, 5, "processing_time_days", "số nguyên")
	wantRowError(t, rows, 5, "fee", "số nguyên")
	wantRowError(t, rows, 6, "processing_time_days", "1 đến 365")
	wantRowError(t, rows, 6, "fee", "Lệ phí")
	wantRowError(t, rows, 7, "code", "Mã dịch vụ đã được dùng")
	wantRowError(t, rows, 9, "code", "trùng với dòng 8")
	wantRowError(t, rows, 10, "category_code", "Chọn nhóm dịch vụ")
	if countRows(t, f.db, &models.ServiceType{}) != 1 {
		t.Error("không được tạo dịch vụ nào khi file có lỗi")
	}
}
