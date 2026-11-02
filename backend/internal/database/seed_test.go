package database_test

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/database"
	"github.com/awesome-academy/quoi_golang/backend/internal/formschema"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func countRows(t *testing.T, db *gorm.DB) map[string]int64 {
	t.Helper()
	got := map[string]int64{}
	for name, model := range map[string]any{
		"statuses": &models.ApplicationStatus{}, "categories": &models.ServiceCategory{}, "departments": &models.Department{},
		"staff": &models.StaffAccount{}, "citizens": &models.Citizen{}, "services": &models.ServiceType{},
		"applications": &models.Application{}, "histories": &models.ApplicationHistory{}, "notifications": &models.Notification{},
	} {
		var n int64
		if err := db.Model(model).Count(&n).Error; err != nil {
			t.Fatal(err)
		}
		got[name] = n
	}
	return got
}

func TestSeed_CreatesDataOnceAndIsIdempotent(t *testing.T) {
	db := testutil.DB(t)
	ctx := context.Background()
	admin := database.SuperAdmin{Email: "  Admin@DVC.local ", Password: "secret-123"}

	res, err := database.Seed(ctx, db, database.SeedOptions{SuperAdmin: admin, Demo: true})
	if err != nil {
		t.Fatalf("Seed lần 1: %v", err)
	}
	if !res.SuperAdminCreated || !res.DemoSeeded {
		t.Fatalf("Seed lần 1 = %+v, muốn tạo cả super admin lẫn dữ liệu demo", res)
	}
	first := countRows(t, db)
	want := map[string]int64{"statuses": 5, "categories": 5, "departments": 6, "staff": 10, "citizens": 3, "services": 21, "applications": 8}
	for k, v := range want {
		if first[k] != v {
			t.Errorf("số %s = %d, muốn %d", k, first[k], v)
		}
	}

	res, err = database.Seed(ctx, db, database.SeedOptions{SuperAdmin: admin, Demo: true})
	if err != nil {
		t.Fatalf("Seed lần 2: %v", err)
	}
	if res.SuperAdminCreated || res.DemoSeeded {
		t.Errorf("Seed lần 2 = %+v, muốn không tạo thêm gì", res)
	}
	second := countRows(t, db)
	for k, v := range first {
		if second[k] != v {
			t.Errorf("sau Seed lần 2, số %s = %d, muốn giữ nguyên %d", k, second[k], v)
		}
	}

	var sa models.StaffAccount
	if err := db.Where("role = ?", models.RoleSuperAdmin).First(&sa).Error; err != nil {
		t.Fatal(err)
	}
	if sa.Email != "admin@dvc.local" || sa.DepartmentID != nil || sa.MustChangePassword {
		t.Errorf("super admin = %s, phòng ban %v, bắt đổi mật khẩu %v; muốn email chuẩn hóa, không phòng ban, không bắt đổi",
			sa.Email, sa.DepartmentID, sa.MustChangePassword)
	}
	if bcrypt.CompareHashAndPassword([]byte(sa.PasswordHash), []byte("secret-123")) != nil {
		t.Error("mật khẩu super admin không khớp giá trị từ env")
	}

	// Tài khoản demo cho các luồng phòng ban: manager chưa thuộc phòng nào, manager phải đổi mật khẩu,
	// cán bộ Điện lực thứ hai cùng phụ trách EVN-CAPMOI (gỡ / chuyển phòng kèm phân công).
	var free, mustChange models.StaffAccount
	db.Where("email = ?", "manager.dienluc@dvc.local").First(&free)
	db.Where("email = ?", "manager.tuphap2@dvc.local").First(&mustChange)
	if free.Role != models.RoleManager || free.DepartmentID != nil || !mustChange.MustChangePassword || mustChange.DepartmentID == nil {
		t.Errorf("manager.dienluc phòng %v (muốn không có), manager.tuphap2 bắt đổi mật khẩu %v phòng %v",
			free.DepartmentID, mustChange.MustChangePassword, mustChange.DepartmentID)
	}
	var cth int64
	db.Model(&models.ServiceAssignment{}).
		Joins("JOIN service_types ON service_types.id = service_assignments.service_type_id").
		Where("service_types.code = ?", "EVN-CAPMOI").Count(&cth)
	if cth != 2 {
		t.Errorf("dịch vụ EVN-CAPMOI có %d cán bộ phụ trách, muốn 2", cth)
	}
}

func TestSeed_SkipsSuperAdminWithoutEnv(t *testing.T) {
	db := testutil.DB(t)
	res, err := database.Seed(context.Background(), db, database.SeedOptions{Demo: true})
	if err != nil {
		t.Fatal(err)
	}
	var n int64
	db.Model(&models.StaffAccount{}).Where("role = ?", models.RoleSuperAdmin).Count(&n)
	if res.SuperAdminCreated || n != 0 {
		t.Errorf("SuperAdminCreated = %v, số super admin = %d; muốn bỏ qua khi env trống", res.SuperAdminCreated, n)
	}
}

func TestSeed_DemoDataFollowsBusinessRules(t *testing.T) {
	db := testutil.DB(t)
	if _, err := database.Seed(context.Background(), db, database.SeedOptions{Demo: true}); err != nil {
		t.Fatal(err)
	}

	var departments []models.Department
	db.Order("code").Find(&departments)
	for _, d := range departments {
		if d.LeaderID == nil {
			continue
		}
		var leader models.StaffAccount
		db.First(&leader, *d.LeaderID)
		if leader.Role != models.RoleManager || leader.DepartmentID == nil || *leader.DepartmentID != d.ID {
			t.Errorf("trưởng phòng %s là %s (role %s), muốn manager thuộc chính phòng đó", d.Code, leader.Email, leader.Role)
		}
	}

	var apps []models.Application
	db.Order("id").Find(&apps)
	byStatus := map[models.StatusCode]int{}
	codePattern := regexp.MustCompile(`^HS-\d{8}-\d{6}$`)
	for _, a := range apps {
		byStatus[a.Status]++
		if !codePattern.MatchString(a.Code) {
			t.Errorf("mã hồ sơ %q sai định dạng", a.Code)
		}
		var last models.ApplicationHistory
		db.Where("application_id = ? AND recipient_id IS NOT NULL", a.ID).Order("created_at DESC").First(&last)
		if a.AssigneeID != nil && (last.RecipientID == nil || *last.RecipientID != *a.AssigneeID) {
			t.Errorf("hồ sơ %s: người đang giữ %v khác người nhận cuối trong lịch sử %v", a.Code, a.AssigneeID, last.RecipientID)
		}
		// form_fields là bản chụp trường đang bật của dịch vụ lúc nộp (dịch vụ demo đều có form).
		var svc models.ServiceType
		db.First(&svc, a.ServiceTypeID)
		var snapshot, current []formschema.Field
		if err := json.Unmarshal(a.FormFields, &snapshot); err != nil || len(snapshot) == 0 {
			t.Errorf("hồ sơ %s: form_fields = %s, muốn bản chụp trường đang bật", a.Code, a.FormFields)
		}
		_ = json.Unmarshal(svc.FormFields, &current)
		for _, f := range current {
			if f.IsActive() != slices.ContainsFunc(snapshot, func(x formschema.Field) bool { return x.Key == f.Key }) {
				t.Errorf("hồ sơ %s: trường %s (bật = %v) không khớp bản chụp", a.Code, f.Key, f.IsActive())
			}
		}
		if (a.Status == models.StatusApproved || a.Status == models.StatusRejected) && a.DecidedAt == nil {
			t.Errorf("hồ sơ %s đã %s nhưng thiếu decided_at", a.Code, a.Status)
		}
	}
	want := map[models.StatusCode]int{models.StatusReceived: 1, models.StatusProcessing: 2, models.StatusSupplementRequired: 1,
		models.StatusApproved: 2, models.StatusRejected: 2}
	for s, n := range want {
		if byStatus[s] != n {
			t.Errorf("số hồ sơ %s = %d, muốn %d", s, byStatus[s], n)
		}
	}

	// Nhật ký demo phải cũ hơn mốc tối thiểu được xóa (30 ngày) để demo "Xóa log cũ" trên DB mới.
	var logs, recent int64
	db.Model(&models.ActivityLog{}).Count(&logs)
	db.Model(&models.ActivityLog{}).Where("created_at > ?", time.Now().AddDate(0, 0, -31)).Count(&recent)
	if logs == 0 || recent != 0 {
		t.Errorf("nhật ký demo: %d dòng, %d dòng trong 31 ngày gần đây; muốn có dòng và đều cũ hơn 31 ngày", logs, recent)
	}
}
