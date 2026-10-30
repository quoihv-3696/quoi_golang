package database

import (
	"time"

	"gorm.io/gorm"

	m "github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// demoOrganization giữ các bản ghi demo đã tạo, tra theo mã / khóa ngắn để seed dịch vụ và hồ sơ.
type demoOrganization struct {
	categories  map[string]*m.ServiceCategory
	departments map[string]*m.Department
	staff       map[string]*m.StaffAccount
	services    map[string]*m.ServiceType
	assignees   map[string][]string // mã dịch vụ → khóa cán bộ phụ trách
	citizens    []*m.Citizen
}

// Danh mục demo theo các nhóm dịch vụ công trên VNeID, cùng dữ liệu mẫu của trang công dân
// (frontend/src/lib/service-catalog-sample). Lệ phí, thời hạn, cơ quan và giấy tờ chỉ là số liệu minh họa.
func seedDemoOrganization(tx *gorm.DB, passwordHash string) (*demoOrganization, error) {
	org := &demoOrganization{
		categories:  map[string]*m.ServiceCategory{},
		departments: map[string]*m.Department{},
		staff:       map[string]*m.StaffAccount{},
		services:    map[string]*m.ServiceType{},
		assignees:   map[string][]string{},
	}

	for i, c := range []m.ServiceCategory{
		{Code: "CT", Name: "Đăng ký và quản lý cư trú",
			Description: ptr("Đăng ký thường trú, tạm trú, thông báo lưu trú, khai báo tạm vắng, xác nhận và điều chỉnh thông tin cư trú.")},
		{Code: "CC", Name: "Cấp và quản lý căn cước",
			Description: ptr("Cấp mới, cấp đổi, cấp lại thẻ căn cước và xác nhận số Chứng minh nhân dân cũ.")},
		{Code: "TP", Name: "Tư pháp - Hộ tịch", Description: ptr("Lý lịch tư pháp, đăng ký khai sinh, đăng ký khai tử.")},
		{Code: "GT", Name: "Phương tiện giao thông và xuất nhập cảnh", Description: ptr("Đăng ký xe và cấp hộ chiếu phổ thông.")},
		{Code: "EVN", Name: "Dịch vụ ngành Điện (EVN)",
			Description: ptr("Cấp điện mới, thay đổi hợp đồng mua bán điện, tạm ngừng và cấp điện trở lại.")},
	} {
		c.SortOrder = i + 1
		org.categories[c.Code] = &c
		if err := tx.Create(org.categories[c.Code]).Error; err != nil {
			return nil, err
		}
	}

	for _, d := range []m.Department{
		{Code: "CAP", Name: "Công an phường", Address: ptr("Số 5 Lê Lợi, phường Trung tâm")},
		{Code: "CAT", Name: "Phòng Cảnh sát QLHC về TTXH - Công an tỉnh", Address: ptr("Số 2 Trần Hưng Đạo")},
		{Code: "XNC", Name: "Phòng Quản lý xuất nhập cảnh - Công an tỉnh", Address: ptr("Số 2 Trần Hưng Đạo")},
		{Code: "STP", Name: "Sở Tư pháp", Address: ptr("Số 8 Lý Thường Kiệt")},
		{Code: "TPHT", Name: "Phòng Tư pháp - Hộ tịch", Address: ptr("Tầng 1, UBND quận, 12 Lê Lợi")},
		{Code: "DL", Name: "Điện lực quận", Address: ptr("Số 20 Hai Bà Trưng")},
	} {
		org.departments[d.Code] = &d
		if err := tx.Create(org.departments[d.Code]).Error; err != nil {
			return nil, err
		}
	}

	// Phòng DL cố ý chưa có trưởng phòng để demo hồ sơ chưa trình duyệt được; CAT, XNC, STP chưa có cán bộ (dịch vụ
	// chưa ai phụ trách). manager.dienluc chưa thuộc phòng nào (demo đặt làm trưởng phòng DL), manager.tuphap2 phải đổi
	// mật khẩu lần đầu.
	for _, s := range []struct {
		key, email, name, dept string
		role                   m.StaffRole
		leads, mustChange      bool
	}{
		{"manager.congan", "manager.congan@dvc.local", "Phạm Quốc Huy", "CAP", m.RoleManager, true, false},
		{"manager.tuphap", "manager.tuphap@dvc.local", "Nguyễn Thị Hạnh", "TPHT", m.RoleManager, true, false},
		{"staff.congan1", "staff.congan1@dvc.local", "Hoàng Minh Tuấn", "CAP", m.RoleStaff, false, false},
		{"staff.tuphap1", "staff.tuphap1@dvc.local", "Trần Văn Nam", "TPHT", m.RoleStaff, false, false},
		{"staff.tuphap2", "staff.tuphap2@dvc.local", "Lê Thị Mai", "TPHT", m.RoleStaff, false, false},
		{"staff.dienluc1", "staff.dienluc1@dvc.local", "Đỗ Thu Trang", "DL", m.RoleStaff, false, false},
		{"manager.dienluc", "manager.dienluc@dvc.local", "Vũ Đức Long", "", m.RoleManager, false, false},
		{"staff.dienluc2", "staff.dienluc2@dvc.local", "Bùi Thanh Hà", "DL", m.RoleStaff, false, false},
		{"manager.tuphap2", "manager.tuphap2@dvc.local", "Ngô Thị Lan", "TPHT", m.RoleManager, false, true},
	} {
		dept := org.departments[s.dept] // nil khi cán bộ chưa thuộc phòng nào
		account := &m.StaffAccount{Email: s.email, PasswordHash: passwordHash, FullName: s.name,
			Role: s.role, Status: m.AccountActive, MustChangePassword: s.mustChange}
		if dept != nil {
			account.DepartmentID = &dept.ID
		}
		if err := tx.Create(account).Error; err != nil {
			return nil, err
		}
		org.staff[s.key] = account
		if s.leads {
			if err := tx.Model(dept).Update("leader_id", account.ID).Error; err != nil {
				return nil, err
			}
		}
	}

	if err := seedDemoCatalog(tx, org); err != nil {
		return nil, err
	}

	for _, c := range []m.Citizen{
		{CitizenIDNumber: "001090012345", FullName: "Nguyễn Văn An", Gender: m.GenderMale, DateOfBirth: date(1990, 5, 12),
			PermanentAddress: "Số 5 Hàng Bài, Hoàn Kiếm, Hà Nội", Phone: "0912345678", Email: "an.nguyen@example.com"},
		{CitizenIDNumber: "079195067890", FullName: "Trần Thị Bình", Gender: m.GenderFemale, DateOfBirth: date(1995, 8, 3),
			PermanentAddress: "45 Nguyễn Huệ, Quận 1, TP Hồ Chí Minh", Phone: "0987654321", Email: "binh.tran@example.com"},
		{CitizenIDNumber: "048088001234", FullName: "Lê Minh Châu", Gender: m.GenderMale, DateOfBirth: date(1988, 1, 20),
			PermanentAddress: "12 Bạch Đằng, Hải Châu, Đà Nẵng", Phone: "0905123456", Email: "chau.le@example.com"},
	} {
		c.PasswordHash, c.Status, c.EmailNotifications = passwordHash, m.AccountActive, true
		if err := tx.Create(&c).Error; err != nil {
			return nil, err
		}
		org.citizens = append(org.citizens, &c)
	}
	return org, nil
}

func date(y int, mo time.Month, d int) time.Time { return time.Date(y, mo, d, 0, 0, 0, 0, time.UTC) }
