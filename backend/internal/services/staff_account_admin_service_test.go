package services_test

import (
	"context"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
)

func TestStaffAdminCreate_ValidatesEachField(t *testing.T) {
	f := newAccountAdminFixture(t)
	cases := []struct {
		name   string
		edit   func(*dto.CreateStaffAccountRequest)
		fields []string
	}{
		{"email sai", func(r *dto.CreateStaffAccountRequest) { r.Email = "khong-phai-email" }, []string{"email"}},
		{"mật khẩu ngắn", func(r *dto.CreateStaffAccountRequest) { r.Password = "1234567" }, []string{"password"}},
		{"họ tên rỗng", func(r *dto.CreateStaffAccountRequest) { r.FullName = " " }, []string{"full_name"}},
		{"vai trò sai", func(r *dto.CreateStaffAccountRequest) { r.Role = "boss" }, []string{"role"}},
		{"SĐT sai", func(r *dto.CreateStaffAccountRequest) { r.Phone = ptr("abc") }, []string{"phone"}},
		{"địa chỉ quá dài", func(r *dto.CreateStaffAccountRequest) { r.Address = ptr(strings.Repeat("a", 501)) }, []string{"address"}},
		{"staff thiếu phòng", func(r *dto.CreateStaffAccountRequest) { r.DepartmentID = nil }, []string{"department_id"}},
		{"manager thiếu phòng", func(r *dto.CreateStaffAccountRequest) { r.Role, r.DepartmentID = "manager", nil }, []string{"department_id"}},
		{"super admin có phòng", func(r *dto.CreateStaffAccountRequest) { r.Role = "super_admin" }, []string{"department_id"}},
		{"phòng không tồn tại", func(r *dto.CreateStaffAccountRequest) { r.DepartmentID = ptr(uint(9999)) }, []string{"department_id"}},
		{"nhiều ô sai", func(r *dto.CreateStaffAccountRequest) { r.Email, r.FullName = "x", "" }, []string{"email", "full_name"}},
	}
	for _, tc := range cases {
		_, err := f.staff.Create(context.Background(), f.validStaff(tc.edit))
		wantFields(t, tc.name, wantAppErr(t, err, 422).Fields, tc.fields...)
	}
	// Phòng đã xóa cũng là 422.
	f.db.Delete(f.dept)
	_, err := f.staff.Create(context.Background(), f.validStaff(nil))
	wantFields(t, "phòng đã xóa", wantAppErr(t, err, 422).Fields, "department_id")
	var n int64
	f.db.Model(&models.StaffAccount{}).Where("email <> ?", f.admin.Email).Count(&n)
	if n != 0 {
		t.Errorf("dữ liệu sai vẫn tạo %d cán bộ", n)
	}
}

func TestStaffAdminCreate_NormalizesDuplicatesAndLogs(t *testing.T) {
	f := newAccountAdminFixture(t)
	ctx := context.Background()
	row, err := f.staff.Create(ctx, f.validStaff(nil))
	if err != nil {
		t.Fatal(err)
	}
	if row.Email != "nam@dvc.local" || row.FullName != "Trần Văn Nam" || row.Phone == nil || *row.Phone != "0912345678" {
		t.Errorf("chưa chuẩn hóa: %+v", row.StaffAccount)
	}
	if !row.MustChangePassword || row.Status != models.AccountActive || row.DepartmentName == nil || row.PasswordHash == "mat-khau-tam" {
		t.Errorf("must_change_password / status / phòng / hash sai: %+v", row)
	}
	if logCount(t, f.db, models.ActionStaffAccountCreate, row.ID) != 1 || logCount(t, f.db, models.ActionStaffAssign, row.ID) != 1 {
		t.Error("tạo cán bộ có phòng phải ghi staff_account.create và staff.assign")
	}
	noPasswordInLogs(t, f.db, "mat-khau-tam")

	_, err = f.staff.Create(ctx, f.validStaff(func(r *dto.CreateStaffAccountRequest) { r.Email = "NAM@dvc.LOCAL" }))
	wantFields(t, "trùng email", wantAppErr(t, err, 409).Fields, "email")

	// Super admin tạo không phòng, không ghi staff.assign; email của cán bộ đã xóa dùng lại được.
	admin2, err := f.staff.Create(ctx, f.validStaff(func(r *dto.CreateStaffAccountRequest) {
		r.Email, r.Role, r.DepartmentID = "admin2@dvc.local", "super_admin", nil
	}))
	if err != nil || admin2.DepartmentID != nil || logCount(t, f.db, models.ActionStaffAssign, admin2.ID) != 0 {
		t.Fatalf("tạo super admin: %+v, %v", admin2, err)
	}
	f.db.Delete(&models.StaffAccount{ID: row.ID})
	if _, err := f.staff.Create(ctx, f.validStaff(nil)); err != nil {
		t.Errorf("email của cán bộ đã xóa phải dùng lại được: %v", err)
	}
}

func TestStaffAdminList_ValidatesQueryAndFilters(t *testing.T) {
	f := newAccountAdminFixture(t)
	ctx := context.Background()
	page := pagination.Page{Page: 1, Size: 20}
	_, _, err := f.staff.List(ctx, dto.StaffAccountListQuery{Role: "boss", Status: "x", Q: "a\x00"}, page)
	wantFields(t, "tham số sai", wantAppErr(t, err, 422).Fields, "role", "status", "q")

	if _, err := f.staff.Create(ctx, f.validStaff(nil)); err != nil {
		t.Fatal(err)
	}
	rows, total, err := f.staff.List(ctx, dto.StaffAccountListQuery{Role: "staff", DepartmentID: f.dept.ID, Q: "tran van"}, page)
	if err != nil || total != 1 || len(rows) != 1 || rows[0].Email != "nam@dvc.local" {
		t.Errorf("lọc: %d dòng, total %d, %v", len(rows), total, err)
	}
	if _, err := f.staff.Get(ctx, 9999); err == nil {
		t.Error("Get id không có phải 404")
	}
}

func TestStaffAdminLockUnlock_SelfGuardAndLogs(t *testing.T) {
	f := newAccountAdminFixture(t)
	ctx := context.Background()
	other, _ := f.staff.Create(ctx, f.validStaff(nil))

	wantFields(t, "tự khóa", wantAppErr(t, f.staff.Lock(ctx, f.admin.ID, f.admin.ID), 422).Fields, "id")
	if reloadStaff(t, f.db, f.admin.ID).Status != models.AccountActive {
		t.Error("tự khóa không được thay đổi dữ liệu")
	}
	if err := f.staff.Lock(ctx, f.admin.ID, other.ID); err != nil || reloadStaff(t, f.db, other.ID).Status != models.AccountLocked {
		t.Fatalf("khóa: %v", err)
	}
	if err := f.staff.Lock(ctx, f.admin.ID, other.ID); err != nil || logCount(t, f.db, models.ActionStaffAccountLock, other.ID) != 1 {
		t.Errorf("khóa lần hai không làm gì thêm: %v", err)
	}
	if err := f.staff.Unlock(ctx, other.ID); err != nil || reloadStaff(t, f.db, other.ID).Status != models.AccountActive {
		t.Fatalf("mở khóa: %v", err)
	}
	if logCount(t, f.db, models.ActionStaffAccountUnlock, other.ID) != 1 {
		t.Error("mở khóa phải ghi staff_account.unlock")
	}
	wantAppErr(t, f.staff.Lock(ctx, f.admin.ID, 9999), 404)
	wantAppErr(t, f.staff.Unlock(ctx, 9999), 404)
}

func TestStaffAdminResetPassword(t *testing.T) {
	f := newAccountAdminFixture(t)
	ctx := context.Background()
	row, _ := f.staff.Create(ctx, f.validStaff(nil))
	f.db.Model(&models.StaffAccount{}).Where("id = ?", row.ID).Update("must_change_password", false)
	before := reloadStaff(t, f.db, row.ID)

	wantFields(t, "mật khẩu yếu", wantAppErr(t, f.staff.ResetPassword(ctx, f.admin.ID, row.ID, dto.ResetPasswordRequest{Password: "123"}), 422).Fields, "password")
	if err := f.staff.ResetPassword(ctx, f.admin.ID, row.ID, dto.ResetPasswordRequest{Password: "mat-khau-moi-1"}); err != nil {
		t.Fatal(err)
	}
	after := reloadStaff(t, f.db, row.ID)
	if after.PasswordHash == before.PasswordHash || !after.MustChangePassword || after.PasswordChangedAt == nil {
		t.Errorf("sau cấp lại mật khẩu: %+v", after)
	}
	if logCount(t, f.db, models.ActionStaffAccountReset, row.ID) != 1 {
		t.Error("cấp lại mật khẩu phải ghi staff_account.password_reset")
	}
	noPasswordInLogs(t, f.db, "mat-khau-moi-1")
	wantAppErr(t, f.staff.ResetPassword(ctx, f.admin.ID, 9999, dto.ResetPasswordRequest{Password: "mat-khau-moi-1"}), 404)
	// Không tự cấp lại cho mình (tự đổi qua đổi mật khẩu): 422 ô id, mật khẩu và phiên giữ nguyên.
	self := reloadStaff(t, f.db, f.admin.ID)
	wantFields(t, "tự cấp lại", wantAppErr(t, f.staff.ResetPassword(ctx, f.admin.ID, f.admin.ID, dto.ResetPasswordRequest{Password: "mat-khau-moi-1"}), 422).Fields, "id")
	if after := reloadStaff(t, f.db, f.admin.ID); after.PasswordHash != self.PasswordHash || after.PasswordChangedAt != nil {
		t.Errorf("tự cấp lại bị chặn mà tài khoản vẫn đổi: %+v", after)
	}
}
