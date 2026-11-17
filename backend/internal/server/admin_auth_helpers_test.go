package server_test

import (
	"net/http"
	"testing"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

const staffPassword = "mat-khau-manh"

// createStaff tạo cán bộ mật khẩu staffPassword thuộc "Phòng Tư pháp"; mutate đổi trường trước khi lưu.
func createStaff(t *testing.T, db *gorm.DB, email string, role models.StaffRole, mutate func(*models.StaffAccount)) *models.StaffAccount {
	t.Helper()
	hash, err := auth.HashPassword(staffPassword)
	if err != nil {
		t.Fatal(err)
	}
	dept := &models.Department{Code: "D-" + email, Name: "Phòng Tư pháp"}
	if err := db.Create(dept).Error; err != nil {
		t.Fatal(err)
	}
	s := &models.StaffAccount{Email: email, PasswordHash: hash, FullName: "Cán bộ " + string(role), Role: role,
		Status: models.AccountActive, DepartmentID: &dept.ID}
	if mutate != nil {
		mutate(s)
	}
	if err := db.Create(s).Error; err != nil {
		t.Fatal(err)
	}
	return s
}

func (s authServer) loginStaff(t *testing.T, email, password string, opts ...testutil.Option) testutil.Response {
	t.Helper()
	body := `{"email":"` + email + `","password":"` + password + `"}`
	return testutil.Do(t, s.e, http.MethodPost, "/api/admin/auth/login", append([]testutil.Option{testutil.WithJSON(body)}, opts...)...)
}

// staffToken đăng nhập thành công rồi trả token; dừng test nếu lỗi.
func (s authServer) staffToken(t *testing.T, email string) string {
	t.Helper()
	res := s.loginStaff(t, email, staffPassword)
	if res.Status != http.StatusOK {
		t.Fatalf("đăng nhập %s: %d %s", email, res.Status, res.Body)
	}
	return res.JSON["access_token"].(string)
}

// adminCookie lấy cookie admin_token (cookie cũ, nay chỉ bị xóa) trong Set-Cookie của response; nil nếu không có.
func adminCookie(res testutil.Response) *http.Cookie {
	for _, c := range (&http.Response{Header: res.Header}).Cookies() {
		if c.Name == auth.AdminCookie {
			return c
		}
	}
	return nil
}
