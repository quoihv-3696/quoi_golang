package database

import (
	"context"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// SeedPassword là mật khẩu của mọi tài khoản demo (không áp dụng cho super admin lấy từ env).
const SeedPassword = "password123"

// SuperAdmin là tài khoản quản trị đầu tiên, lấy từ SUPER_ADMIN_EMAIL / SUPER_ADMIN_PASSWORD.
type SuperAdmin struct {
	Email    string
	Password string
}

// SeedOptions chọn những gì cần seed ngoài bảng trạng thái.
type SeedOptions struct {
	SuperAdmin SuperAdmin
	// Demo tạo tài khoản và hồ sơ mẫu dùng chung mật khẩu SeedPassword; chỉ bật ở môi trường dev / demo.
	Demo bool
}

type SeedResult struct {
	SuperAdminCreated bool
	DemoSeeded        bool
	// Warnings là điều người vận hành cần biết, ví dụ chưa có super admin hoặc mật khẩu super admin yếu.
	Warnings []string
}

const minSuperAdminPasswordLen = 12

// seedLockKey là khóa advisory giữ trong transaction seed: nhiều instance khởi động cùng lúc seed lần lượt,
// không cùng thấy "chưa có super admin" rồi cùng tạo.
const seedLockKey = 20261028

// Seed luôn cập nhật bảng trạng thái, tạo super admin nếu chưa có, và chỉ thêm dữ liệu demo khi được bật
// và DB còn trống. Chạy lại nhiều lần không sinh dữ liệu trùng.
func Seed(ctx context.Context, db *gorm.DB, opts SeedOptions) (SeedResult, error) {
	var res SeedResult
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(?)", seedLockKey).Error; err != nil {
			return fmt.Errorf("khóa seed: %w", err)
		}
		if err := SeedStatuses(tx); err != nil {
			return err
		}
		var err error
		res.SuperAdminCreated, res.Warnings, err = ensureSuperAdmin(tx, opts.SuperAdmin)
		if err != nil || !opts.Demo {
			return err
		}
		res.DemoSeeded, err = seedDemo(tx)
		return err
	})
	return res, err
}

// SeedStatuses ghi (hoặc cập nhật) 5 trạng thái hồ sơ.
func SeedStatuses(db *gorm.DB) error {
	statuses := []models.ApplicationStatus{
		{Code: models.StatusReceived, Name: "Đã tiếp nhận", SortOrder: 1},
		{Code: models.StatusProcessing, Name: "Đang xử lý", SortOrder: 2},
		{Code: models.StatusSupplementRequired, Name: "Yêu cầu bổ sung", SortOrder: 3},
		{Code: models.StatusApproved, Name: "Đã duyệt", SortOrder: 4, IsFinal: true},
		{Code: models.StatusRejected, Name: "Bị từ chối", SortOrder: 5, IsFinal: true},
	}
	err := db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "code"}},
		DoUpdates: clause.AssignmentColumns([]string{"name", "sort_order", "is_final"}),
	}).Create(&statuses).Error
	if err != nil {
		return fmt.Errorf("seed trạng thái hồ sơ: %w", err)
	}
	return nil
}

func ensureSuperAdmin(tx *gorm.DB, admin SuperAdmin) (bool, []string, error) {
	email := strings.ToLower(strings.TrimSpace(admin.Email))
	if email == "" || admin.Password == "" {
		var n int64
		if err := tx.Model(&models.StaffAccount{}).Where("role = ?", models.RoleSuperAdmin).Count(&n).Error; err != nil {
			return false, nil, err
		}
		if n == 0 {
			return false, []string{"SUPER_ADMIN_EMAIL / SUPER_ADMIN_PASSWORD chưa đặt: hệ thống chưa có tài khoản quản trị"}, nil
		}
		return false, nil, nil
	}

	var existing models.StaffAccount
	// So theo lower(email) như unique index: bản ghi cũ lưu khác hoa thường vẫn được nhận ra.
	if err := tx.Where("lower(email) = ?", email).Limit(1).Find(&existing).Error; err != nil {
		return false, nil, err
	}
	if existing.ID != 0 {
		if existing.Role != models.RoleSuperAdmin {
			return false, []string{fmt.Sprintf("email %s đã thuộc tài khoản role %s: không tạo super admin", email, existing.Role)}, nil
		}
		return false, nil, nil
	}

	var warnings []string
	if len(admin.Password) < minSuperAdminPasswordLen || strings.HasPrefix(admin.Password, "change-me") {
		warnings = append(warnings, fmt.Sprintf(
			"mật khẩu super admin yếu hoặc còn là giá trị mẫu: đặt SUPER_ADMIN_PASSWORD ít nhất %d ký tự", minSuperAdminPasswordLen))
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(admin.Password), bcrypt.DefaultCost)
	if err != nil {
		return false, nil, fmt.Errorf("hash mật khẩu super admin: %w", err)
	}
	account := models.StaffAccount{
		Email:        email,
		PasswordHash: string(hash),
		FullName:     "Quản trị hệ thống",
		Role:         models.RoleSuperAdmin,
		Status:       models.AccountActive,
	}
	if err := tx.Create(&account).Error; err != nil {
		return false, nil, fmt.Errorf("tạo super admin: %w", err)
	}
	return true, warnings, nil
}

func seedDemo(tx *gorm.DB) (bool, error) {
	var n int64
	// Đếm cả phòng ban đã xóa mềm: DB đã từng có dữ liệu thì không seed lại (tài khoản demo vẫn còn → trùng email).
	if err := tx.Unscoped().Model(&models.Department{}).Count(&n).Error; err != nil {
		return false, err
	}
	if n > 0 {
		return false, nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(SeedPassword), bcrypt.DefaultCost)
	if err != nil {
		return false, fmt.Errorf("hash mật khẩu demo: %w", err)
	}
	org, err := seedDemoOrganization(tx, string(hash))
	if err != nil {
		return false, fmt.Errorf("seed tổ chức demo: %w", err)
	}
	if err := seedDemoApplications(tx, org); err != nil {
		return false, fmt.Errorf("seed hồ sơ demo: %w", err)
	}
	if err := seedDemoActivityLogs(tx, org, time.Now()); err != nil {
		return false, fmt.Errorf("seed nhật ký demo: %w", err)
	}
	return true, nil
}

func ptr[T any](v T) *T { return &v }
