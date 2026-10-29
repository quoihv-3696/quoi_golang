package database

import (
	"time"

	"gorm.io/gorm"

	m "github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// demoOrganization giữ các bản ghi demo đã tạo, tra theo mã / khóa ngắn để seed hồ sơ.
type demoOrganization struct {
	departments map[string]*m.Department
	staff       map[string]*m.StaffAccount
	services    map[string]*m.ServiceType
	assignees   map[string][]string // mã dịch vụ → khóa cán bộ phụ trách
	citizens    []*m.Citizen
}

type formField struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Type     string   `json:"type"`
	Required bool     `json:"required"`
	Options  []string `json:"options,omitempty"`
}

func seedDemoOrganization(tx *gorm.DB, passwordHash string) (*demoOrganization, error) {
	org := &demoOrganization{
		departments: map[string]*m.Department{},
		staff:       map[string]*m.StaffAccount{},
		services:    map[string]*m.ServiceType{},
		assignees:   map[string][]string{},
	}

	categories := map[string]*m.ServiceCategory{}
	for _, c := range []m.ServiceCategory{
		{Code: "HCC", Name: "Hành chính công"}, {Code: "GD", Name: "Giáo dục"}, {Code: "YT", Name: "Y tế"},
		{Code: "XD", Name: "Xây dựng"}, {Code: "TN", Name: "Tài nguyên"},
	} {
		categories[c.Code] = &c
		if err := tx.Create(categories[c.Code]).Error; err != nil {
			return nil, err
		}
	}

	for _, d := range []m.Department{
		{Code: "TPHT", Name: "Phòng Tư pháp - Hộ tịch", Address: ptr("Tầng 1, UBND quận, 12 Lê Lợi")},
		{Code: "QLDT", Name: "Phòng Quản lý đô thị", Address: ptr("Tầng 2, UBND quận, 12 Lê Lợi")},
		{Code: "VHXH", Name: "Phòng Văn hóa - Xã hội", Address: ptr("Tầng 3, UBND quận, 12 Lê Lợi")},
	} {
		org.departments[d.Code] = &d
		if err := tx.Create(org.departments[d.Code]).Error; err != nil {
			return nil, err
		}
	}

	// Phòng VHXH cố ý chưa có trưởng phòng để demo hồ sơ chưa giao được cho ai.
	// manager.vhxh chưa thuộc phòng nào (demo đặt làm trưởng phòng VHXH), manager.tuphap2 phải đổi mật khẩu lần đầu.
	for _, s := range []struct {
		key, email, name, dept string
		role                   m.StaffRole
		leads, mustChange      bool
	}{
		{"manager.tuphap", "manager.tuphap@dvc.local", "Nguyễn Thị Hạnh", "TPHT", m.RoleManager, true, false},
		{"manager.dothi", "manager.dothi@dvc.local", "Phạm Quốc Huy", "QLDT", m.RoleManager, true, false},
		{"staff.tuphap1", "staff.tuphap1@dvc.local", "Trần Văn Nam", "TPHT", m.RoleStaff, false, false},
		{"staff.tuphap2", "staff.tuphap2@dvc.local", "Lê Thị Mai", "TPHT", m.RoleStaff, false, false},
		{"staff.dothi1", "staff.dothi1@dvc.local", "Hoàng Minh Tuấn", "QLDT", m.RoleStaff, false, false},
		{"staff.vhxh1", "staff.vhxh1@dvc.local", "Đỗ Thu Trang", "VHXH", m.RoleStaff, false, false},
		{"manager.vhxh", "manager.vhxh@dvc.local", "Vũ Đức Long", "", m.RoleManager, false, false},
		{"staff.vhxh2", "staff.vhxh2@dvc.local", "Bùi Thanh Hà", "VHXH", m.RoleStaff, false, false},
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

	text := func(key, label string) formField {
		return formField{Key: key, Label: label, Type: "text", Required: true}
	}
	for _, s := range []struct {
		service   m.ServiceType
		category  string
		dept      string
		fields    []formField
		assignees []string
	}{
		{m.ServiceType{Code: "KS", Name: "Đăng ký khai sinh", ProcessingTimeDays: 3},
			"HCC", "TPHT", []formField{text("child_name", "Họ tên trẻ"), {Key: "birth_date", Label: "Ngày sinh", Type: "date", Required: true},
				{Key: "gender", Label: "Giới tính", Type: "select", Required: true, Options: []string{"Nam", "Nữ"}}, text("birth_place", "Nơi sinh")},
			[]string{"staff.tuphap1", "staff.tuphap2"}},
		{m.ServiceType{Code: "KH", Name: "Đăng ký kết hôn", ProcessingTimeDays: 5},
			"HCC", "TPHT", []formField{text("spouse_name", "Họ tên người kết hôn cùng"), text("spouse_cccd", "Số CCCD người kết hôn cùng")},
			[]string{"staff.tuphap1", "staff.tuphap2"}},
		{m.ServiceType{Code: "CPXD", Name: "Cấp giấy phép xây dựng nhà ở riêng lẻ", ProcessingTimeDays: 15, Fee: 75000},
			"XD", "QLDT", []formField{text("land_address", "Địa chỉ thửa đất"), {Key: "floor_area", Label: "Diện tích sàn (m²)", Type: "number", Required: true},
				{Key: "floors", Label: "Số tầng", Type: "number", Required: true}},
			[]string{"staff.dothi1"}},
		{m.ServiceType{Code: "GCN", Name: "Cấp giấy chứng nhận quyền sử dụng đất lần đầu", ProcessingTimeDays: 30, Fee: 100000},
			"TN", "QLDT", []formField{text("land_address", "Địa chỉ thửa đất"), {Key: "land_area", Label: "Diện tích (m²)", Type: "number", Required: true},
				{Key: "land_use", Label: "Mục đích sử dụng", Type: "select", Required: true, Options: []string{"Đất ở", "Đất nông nghiệp"}}},
			[]string{"staff.dothi1"}},
		{m.ServiceType{Code: "CTH", Name: "Chuyển trường cho học sinh tiểu học", ProcessingTimeDays: 3},
			"GD", "VHXH", []formField{text("student_name", "Họ tên học sinh"), text("current_school", "Trường đang học"), text("new_school", "Trường chuyển đến")},
			[]string{"staff.vhxh1", "staff.vhxh2"}},
		{m.ServiceType{Code: "GPPK", Name: "Cấp giấy phép hoạt động phòng khám tư nhân", ProcessingTimeDays: 30, Fee: 4300000},
			"YT", "VHXH", []formField{text("clinic_name", "Tên phòng khám"), text("clinic_address", "Địa chỉ phòng khám")},
			nil},
	} {
		svc := s.service
		svc.Description = ptr("Thủ tục " + svc.Name + " theo cơ chế một cửa.")
		svc.Requirements = ptr("Tờ khai theo mẫu; bản sao CCCD của người nộp; giấy tờ chứng minh liên quan.")
		svc.CategoryID = categories[s.category].ID
		svc.DepartmentID = org.departments[s.dept].ID
		svc.FormFields = m.MustJSON(s.fields)
		svc.IsActive = true
		if err := tx.Create(&svc).Error; err != nil {
			return nil, err
		}
		org.services[svc.Code] = &svc
		org.assignees[svc.Code] = s.assignees
		for _, key := range s.assignees {
			if err := tx.Create(&m.ServiceAssignment{StaffAccountID: org.staff[key].ID, ServiceTypeID: svc.ID}).Error; err != nil {
				return nil, err
			}
		}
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
