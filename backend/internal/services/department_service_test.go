package services_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

type departmentFixture struct {
	db      *gorm.DB
	svc     *services.DepartmentService
	members *services.DepartmentMembershipService
	admin   *models.StaffAccount
}

func newDepartmentFixture(t *testing.T) departmentFixture {
	t.Helper()
	db := testutil.DB(t)
	store := repository.NewDepartmentStore(db)
	activity := services.NewActivityLogService(repository.NewActivityLogRepository(db))
	return departmentFixture{db: db, svc: services.NewDepartmentService(store, activity, nil),
		members: services.NewDepartmentMembershipService(store, activity),
		admin:   testutil.Staff(t, db, "admin@dvc.local", models.RoleSuperAdmin, nil)}
}

func ptr[T any](v T) *T { return &v }

// fresh trả yêu cầu sửa kèm updated_at hiện tại của phòng ban, như UI vừa tải lại trang (phòng không tồn tại → mốc 0).
func fresh(t *testing.T, db *gorm.DB, id uint, req dto.DepartmentRequest) dto.UpdateDepartmentRequest {
	t.Helper()
	var d models.Department
	db.Unscoped().Limit(1).Find(&d, id)
	return dto.UpdateDepartmentRequest{DepartmentRequest: req, UpdatedAt: &d.UpdatedAt}
}

func reload[T any](t *testing.T, db *gorm.DB, v *T, id uint) *T {
	t.Helper()
	if err := db.Unscoped().First(v, id).Error; err != nil {
		t.Fatal(err)
	}
	return v
}

func TestDepartmentCreate_ValidatesEachField(t *testing.T) {
	f := newDepartmentFixture(t)
	cases := []struct {
		req   dto.DepartmentRequest
		field string
	}{
		{dto.DepartmentRequest{Code: " ", Name: "A"}, "code"},
		{dto.DepartmentRequest{Code: "TP 1", Name: "A"}, "code"},
		{dto.DepartmentRequest{Code: "Tư-pháp", Name: "A"}, "code"},
		{dto.DepartmentRequest{Code: strings.Repeat("A", 51), Name: "A"}, "code"},
		{dto.DepartmentRequest{Code: "TP", Name: "  "}, "name"},
		{dto.DepartmentRequest{Code: "TP", Name: "Phòng\x00"}, "name"},
		{dto.DepartmentRequest{Code: "TP", Name: strings.Repeat("ă", 256)}, "name"},
		{dto.DepartmentRequest{Code: "TP", Name: "A", Address: ptr(strings.Repeat("a", 501))}, "address"},
		{dto.DepartmentRequest{Code: "TP", Name: "A", Address: ptr("\xff")}, "address"},
	}
	for _, tc := range cases {
		_, err := f.svc.Create(context.Background(), tc.req)
		if appErr := wantAppErr(t, err, 422); appErr.Fields[tc.field] == "" {
			t.Errorf("%+v: fields = %v; muốn lỗi ở %s", tc.req, appErr.Fields, tc.field)
		}
	}
	var n int64
	f.db.Model(&models.Department{}).Count(&n)
	if n != 0 {
		t.Errorf("dữ liệu sai vẫn tạo %d phòng ban", n)
	}
}

func TestDepartmentCreate_DuplicateCodeIgnoresCase(t *testing.T) {
	f := newDepartmentFixture(t)
	ctx := context.Background()
	if _, err := f.svc.Create(ctx, dto.DepartmentRequest{Code: " TP ", Name: " Phòng Tư pháp ", Address: ptr("  ")}); err != nil {
		t.Fatal(err)
	}
	_, err := f.svc.Create(ctx, dto.DepartmentRequest{Code: "tp", Name: "Trùng"})
	if appErr := wantAppErr(t, err, 409); appErr.Fields["code"] == "" {
		t.Errorf("fields = %v; muốn lỗi ở code", appErr.Fields)
	}
	var d models.Department
	f.db.First(&d)
	if d.Code != "TP" || d.Name != "Phòng Tư pháp" || d.Address != nil {
		t.Errorf("phải bỏ khoảng trắng, địa chỉ rỗng lưu NULL: %+v", d)
	}
}

func TestDepartmentCreate_LeaderRules(t *testing.T) {
	f := newDepartmentFixture(t)
	ctx := context.Background()
	old := testutil.Department(t, f.db, "OLD")
	busy := testutil.Staff(t, f.db, "busy@dvc.local", models.RoleManager, &old.ID)
	testutil.Application(t, f.db, testutil.ServiceType(t, f.db, "KS", old.ID), &busy.ID, false)
	leading := testutil.Staff(t, f.db, "leading@dvc.local", models.RoleManager, nil)
	f.db.Model(old).Update("leader_id", leading.ID)
	staff := testutil.Staff(t, f.db, "staff@dvc.local", models.RoleStaff, nil)

	cases := []struct {
		name     string
		leaderID uint
		status   int
		message  string // đoạn phải có trong thông báo (409 phải nói rõ lý do, không phải lỗi trùng chung chung)
	}{
		{"không tồn tại", 99999, 422, ""}, {"staff", staff.ID, 422, ""}, {"super admin", f.admin.ID, 422, ""},
		{"đang làm trưởng phòng khác", leading.ID, 409, "đang là trưởng phòng " + old.Name},
		{"còn hồ sơ chưa trả ở phòng cũ", busy.ID, 409, "1 hồ sơ chưa trả kết quả"},
	}
	for i, tc := range cases {
		_, err := f.svc.Create(ctx, dto.DepartmentRequest{Code: "N" + string(rune('A'+i)), Name: "Mới", LeaderID: ptr(tc.leaderID)})
		if appErr := wantAppErr(t, err, tc.status); !strings.Contains(appErr.Message, tc.message) {
			t.Errorf("%s: thông báo %q phải chứa %q", tc.name, appErr.Message, tc.message)
		}
	}
	var n int64
	f.db.Model(&models.Department{}).Count(&n)
	if n != 1 {
		t.Errorf("có %d phòng ban; lỗi trưởng phòng phải rollback cả phòng ban vừa tạo", n)
	}
}

func TestDepartmentCreate_LeaderMovedFromOtherDepartment(t *testing.T) {
	f := newDepartmentFixture(t)
	old := testutil.Department(t, f.db, "OLD")
	manager := testutil.Staff(t, f.db, "manager@dvc.local", models.RoleManager, &old.ID)
	testutil.Assign(t, f.db, manager.ID, testutil.ServiceType(t, f.db, "KS", old.ID).ID)
	testutil.Application(t, f.db, testutil.ServiceType(t, f.db, "XD", old.ID), &manager.ID, true) // đã trả: không chặn

	row, err := f.svc.Create(context.Background(), dto.DepartmentRequest{Code: "NEW", Name: "Mới", LeaderID: &manager.ID})
	if err != nil {
		t.Fatal(err)
	}
	reload(t, f.db, manager, manager.ID)
	if row.LeaderID == nil || *row.LeaderID != manager.ID || manager.DepartmentID == nil || *manager.DepartmentID != row.ID {
		t.Errorf("trưởng phòng phải chuyển sang phòng mới: dept %+v, manager.department_id %v", row.Department, manager.DepartmentID)
	}
	var assignments int64
	f.db.Model(&models.ServiceAssignment{}).Where("staff_account_id = ?", manager.ID).Count(&assignments)
	if assignments != 0 || row.StaffCount != 1 {
		t.Errorf("phân công cũ còn %d (muốn 0), staff_count %d", assignments, row.StaffCount)
	}
	logs := activityLogs(t, f.db)
	if len(logs) != 2 || logs[0].Action != models.ActionDepartmentCreate || logs[1].Action != models.ActionStaffAssign ||
		!strings.Contains(logs[1].Description, "từ "+old.Name) {
		t.Errorf("activity log = %+v; muốn department.create rồi staff.assign (chuyển từ phòng cũ)", logs)
	}
}

func TestDepartmentUpdate_LeaderAndCode(t *testing.T) {
	f := newDepartmentFixture(t)
	ctx := context.Background()
	tp, other := testutil.Department(t, f.db, "TP"), testutil.Department(t, f.db, "QLDT")
	manager := testutil.Staff(t, f.db, "manager@dvc.local", models.RoleManager, &tp.ID)
	f.db.Model(tp).Update("leader_id", manager.ID)

	row, err := f.svc.Update(ctx, tp.ID, fresh(t, f.db, tp.ID, dto.DepartmentRequest{Code: "tp", Name: "Tư pháp", LeaderID: nil}))
	if err != nil || row.LeaderID != nil || row.Code != "tp" || row.StaffCount != 1 {
		t.Fatalf("Update = %+v, %v; muốn bỏ trưởng phòng nhưng manager vẫn là thành viên", row, err)
	}
	_, err = f.svc.Update(ctx, tp.ID, fresh(t, f.db, tp.ID, dto.DepartmentRequest{Code: "qldt", Name: "Trùng"}))
	wantAppErr(t, err, 409)
	_, err = f.svc.Update(ctx, 99999, fresh(t, f.db, 99999, dto.DepartmentRequest{Code: "X", Name: "Y"}))
	wantAppErr(t, err, 404)
	if err := f.db.Delete(other).Error; err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.Update(ctx, other.ID, fresh(t, f.db, other.ID, dto.DepartmentRequest{Code: "X", Name: "Y"}))
	wantAppErr(t, err, 404)
}

// Đặt cùng một manager làm trưởng hai phòng ban song song: khóa dòng cán bộ nên đúng một lần thành công.
func TestDepartmentUpdate_ConcurrentLeaderOnlyOneWins(t *testing.T) {
	f := newDepartmentFixture(t)
	a, b := testutil.Department(t, f.db, "A"), testutil.Department(t, f.db, "B")
	manager := testutil.Staff(t, f.db, "manager@dvc.local", models.RoleManager, nil)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, d := range []*models.Department{a, b} {
		wg.Go(func() {
			_, errs[i] = f.svc.Update(context.Background(), d.ID, fresh(t, f.db, d.ID, dto.DepartmentRequest{Code: d.Code, Name: d.Name, LeaderID: &manager.ID}))
		})
	}
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("errs = %v; muốn đúng một lần thành công", errs)
	}
	var leaders int64
	f.db.Model(&models.Department{}).Where("leader_id = ?", manager.ID).Count(&leaders)
	if leaders != 1 {
		t.Errorf("manager làm trưởng %d phòng; muốn 1", leaders)
	}
}

func TestDepartmentListAndGet_ManagerSeesOnlyOwnDepartment(t *testing.T) {
	f := newDepartmentFixture(t)
	ctx := context.Background()
	tp, other := testutil.Department(t, f.db, "TP"), testutil.Department(t, f.db, "QLDT")
	manager := testutil.Staff(t, f.db, "manager@dvc.local", models.RoleManager, &tp.ID)
	homeless := testutil.Staff(t, f.db, "homeless@dvc.local", models.RoleManager, nil)
	page := pagination.Page{Page: 1, Size: 20}

	if rows, total, err := f.svc.List(ctx, manager, "", page); err != nil || total != 1 || rows[0].ID != tp.ID {
		t.Errorf("manager List = %+v, %d, %v; muốn chỉ phòng mình", rows, total, err)
	}
	if rows, total, err := f.svc.List(ctx, homeless, "", page); err != nil || total != 0 || len(rows) != 0 {
		t.Errorf("manager chưa thuộc phòng: %+v, %d, %v; muốn rỗng", rows, total, err)
	}
	if _, total, _ := f.svc.List(ctx, f.admin, "", page); total != 2 {
		t.Errorf("super admin thấy %d phòng; muốn 2", total)
	}
	_, err := f.svc.Get(ctx, manager, other.ID)
	wantAppErr(t, err, 404)
	if _, err := f.svc.Get(ctx, manager, tp.ID); err != nil {
		t.Errorf("manager xem phòng mình: %v", err)
	}
	_, _, err = f.svc.List(ctx, f.admin, "a\x00", page)
	wantAppErr(t, err, 422)
}
