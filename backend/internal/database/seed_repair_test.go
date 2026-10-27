package database_test

import (
	"context"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/database"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// SeedStatuses phải ghi đè dòng bị sửa tay và chèn lại dòng bị xóa, để bảng tra cứu luôn đúng định nghĩa.
func TestSeed_SeedStatusesRepairsTamperedRows(t *testing.T) {
	db := testutil.DB(t) // testutil đã seed sẵn 5 trạng thái
	execOrFail(t, db, `UPDATE application_statuses SET name = 'Đã sửa sai', sort_order = 99, is_final = true WHERE code = 'received'`)
	execOrFail(t, db, `UPDATE application_statuses SET is_final = false WHERE code = 'approved'`)
	execOrFail(t, db, `DELETE FROM application_statuses WHERE code = 'rejected'`)

	if err := database.SeedStatuses(db); err != nil {
		t.Fatal(err)
	}

	want := []models.ApplicationStatus{
		{Code: models.StatusReceived, Name: "Đã tiếp nhận", SortOrder: 1},
		{Code: models.StatusProcessing, Name: "Đang xử lý", SortOrder: 2},
		{Code: models.StatusSupplementRequired, Name: "Yêu cầu bổ sung", SortOrder: 3},
		{Code: models.StatusApproved, Name: "Đã duyệt", SortOrder: 4, IsFinal: true},
		{Code: models.StatusRejected, Name: "Bị từ chối", SortOrder: 5, IsFinal: true},
	}
	var got []models.ApplicationStatus
	if err := db.Order("sort_order").Find(&got).Error; err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("số trạng thái = %d, muốn %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("trạng thái #%d = %+v, muốn %+v", i, got[i], want[i])
		}
	}
}

// Thiếu email hoặc mật khẩu (kể cả chỉ toàn khoảng trắng) thì không tạo super admin.
func TestSeed_SkipsSuperAdminWhenEmailOrPasswordMissing(t *testing.T) {
	db := testutil.DB(t)
	ctx := context.Background()
	for _, admin := range []database.SuperAdmin{
		{Email: "admin@dvc.local"},
		{Password: "secret-123"},
		{Email: "   ", Password: "secret-123"},
	} {
		res, err := database.Seed(ctx, db, database.SeedOptions{SuperAdmin: admin})
		if err != nil {
			t.Fatalf("Seed(%+v): %v", admin, err)
		}
		if res.SuperAdminCreated {
			t.Errorf("Seed(%+v) đã tạo super admin, muốn bỏ qua", admin)
		}
	}
	var n int64
	if err := db.Model(&models.StaffAccount{}).Where("role = ?", models.RoleSuperAdmin).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("số super admin = %d, muốn 0", n)
	}
}
