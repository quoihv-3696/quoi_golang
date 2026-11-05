package services_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

const importPassword = "Mat-khau-tam-123"

const (
	citizenHeader = "citizen_id_number,full_name,date_of_birth,gender,phone,email,permanent_address,address\n"
	staffHeader   = "email,full_name,phone,address,role,department_code\n"
	deptHeader    = "code,name,address\n"
	serviceHeader = "code,name,category_code,department_code,processing_time_days,fee,description,requirements\n"
)

type importFixture struct {
	db  *gorm.DB
	svc *services.ImportService
}

func newImportFixtureWith(t *testing.T, password string) importFixture {
	t.Helper()
	db := testutil.DB(t)
	activity := services.NewActivityLogService(repository.NewActivityLogRepository(db))
	return importFixture{db: db, svc: services.NewImportService(repository.NewImportRepository(db), activity, password)}
}

func newImportFixture(t *testing.T) importFixture { return newImportFixtureWith(t, importPassword) }

func (f importFixture) run(entity, content string) (int, error) {
	return f.svc.Import(context.Background(), entity, strings.NewReader(content))
}

// wantImportRows đòi err là 422 import_invalid với tổng total lỗi, trả các dòng lỗi.
func wantImportRows(t *testing.T, err error, total int) []apperr.RowError {
	t.Helper()
	appErr := wantAppErr(t, err, 422)
	if appErr.Code != apperr.CodeImportInvalid {
		t.Fatalf("code = %q; muốn %q", appErr.Code, apperr.CodeImportInvalid)
	}
	if !strings.HasPrefix(appErr.Message, fmt.Sprintf("File có %d lỗi", total)) {
		t.Errorf("message = %q; muốn tổng %d lỗi", appErr.Message, total)
	}
	return appErr.Rows
}

// wantRowError đòi có đúng lỗi ở (row, column) và message chứa contains.
func wantRowError(t *testing.T, rows []apperr.RowError, row int, column, contains string) {
	t.Helper()
	for _, r := range rows {
		if r.Row == row && r.Column == column {
			if !strings.Contains(r.Message, contains) {
				t.Errorf("lỗi dòng %d cột %s = %q; muốn chứa %q", row, column, r.Message, contains)
			}
			return
		}
	}
	t.Errorf("không có lỗi dòng %d cột %s trong %+v", row, column, rows)
}

func countRows(t *testing.T, db *gorm.DB, model any) int64 {
	t.Helper()
	var n int64
	if err := db.Unscoped().Model(model).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func TestImportAccounts_NeedStrongDefaultPassword(t *testing.T) {
	for name, password := range map[string]string{"trống": "", "yếu": "ngan", "giá trị mẫu của .env.example": "change-me-import-password",
		"giá trị mẫu viết hoa": " Change-Me-123456"} {
		t.Run(name, func(t *testing.T) {
			f := newImportFixtureWith(t, password)
			for _, entity := range []string{dto.EntityCitizens, dto.EntityStaff} {
				_, err := f.run(entity, "bat-ky")
				if appErr := wantAppErr(t, err, 503); !strings.Contains(appErr.Message, "DEFAULT_USER_PASSWORD") {
					t.Errorf("%s: message = %q; muốn nêu biến cấu hình", entity, appErr.Message)
				}
			}
			// Loại không tạo tài khoản không cần mật khẩu mặc định.
			if n, err := f.run(dto.EntityDepartments, deptHeader+"TP,Phòng TP,\n"); err != nil || n != 1 {
				t.Errorf("departments = %d, %v; muốn 1, nil", n, err)
			}
		})
	}
}

func TestImport_FileErrorsAreFieldFile(t *testing.T) {
	f := newImportFixture(t)
	cases := map[string]string{
		"thiếu cột":      "code,name\nTP,Phòng\n",
		"chỉ header":     deptHeader,
		"không UTF-8":    deptHeader + "TP,\xff\xfe,\n",
		"không file":     "",
		"ngoặc kép hỏng": deptHeader + "TP,\"chưa đóng,\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := f.run(dto.EntityDepartments, content)
			if appErr := wantAppErr(t, err, 422); appErr.Fields["file"] == "" || appErr.Code == apperr.CodeImportInvalid {
				t.Errorf("err = %+v; muốn 422 fields.file", appErr)
			}
		})
	}
	// NUL trong ô mã từng lọt xuống truy vấn tra mã / kiểm trùng (chạy trước validator): Postgres từ chối 0x00 → 500.
	nul := map[string]string{
		dto.EntityDepartments:  deptHeader + "TP\x00,Phòng,\n",
		dto.EntityStaff:        staffHeader + "a@example.com,An,,,staff,TP\x00\n",
		dto.EntityServiceTypes: serviceHeader + "DV\x00,Dịch vụ,LV\x00,TP\x00,5,0,,\n",
	}
	for entity, content := range nul {
		t.Run("NUL trong mã "+entity, func(t *testing.T) {
			_, err := f.run(entity, content)
			if appErr := wantAppErr(t, err, 422); !strings.Contains(appErr.Fields["file"], "NUL") {
				t.Errorf("err = %+v; muốn 422 fields.file báo NUL", appErr)
			}
		})
	}
	if _, err := f.svc.Import(context.Background(), "khong-co", strings.NewReader("x")); err == nil {
		t.Error("loại lạ phải lỗi")
	}
}
