package database

import (
	"time"

	"gorm.io/gorm"

	m "github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// demoStep là một thao tác của cán bộ sau khi hồ sơ được nộp.
type demoStep struct {
	action m.HistoryAction
	by, to string       // khóa cán bộ thao tác / người nhận (forward)
	status m.StatusCode // trạng thái sau thao tác, rỗng = giữ nguyên
	note   string
}

type demoApplication struct {
	citizen  int
	service  string
	formData map[string]any
	steps    []demoStep
}

var demoApplications = []demoApplication{
	{0, "KS", map[string]any{"child_name": "Nguyễn Văn Bảo", "birth_date": "2026-10-01", "gender": "Nam", "birth_place": "Bệnh viện Phụ sản Hà Nội"}, nil},
	{1, "KH", map[string]any{"spouse_name": "Phạm Văn Đức", "spouse_cccd": "001092054321"}, []demoStep{
		{m.ActionForward, "staff.tuphap1", "staff.tuphap2", m.StatusProcessing, "Nhờ kiểm tra giấy xác nhận tình trạng hôn nhân"},
	}},
	{2, "KS", map[string]any{"child_name": "Lê Gia Hân", "birth_date": "2026-09-20", "gender": "Nữ", "birth_place": "Bệnh viện Đà Nẵng"}, []demoStep{
		{m.ActionRequestSupplement, "staff.tuphap1", "", m.StatusSupplementRequired, "Bổ sung bản sao giấy chứng sinh"},
	}},
	{0, "CPXD", map[string]any{"land_address": "Số 8 ngõ 15 Trần Phú", "floor_area": 120, "floors": 4}, []demoStep{
		{m.ActionForward, "staff.dothi1", "manager.dothi", m.StatusProcessing, "Hồ sơ hợp lệ, trình trưởng phòng duyệt"},
	}},
	{1, "GCN", map[string]any{"land_address": "Thửa 102, tờ bản đồ 7", "land_area": 85.5, "land_use": "Đất ở"}, []demoStep{
		{m.ActionForward, "staff.dothi1", "manager.dothi", m.StatusProcessing, "Đã đối chiếu bản đồ địa chính"},
		{m.ActionApprove, "manager.dothi", "", m.StatusApproved, "Đủ điều kiện cấp giấy chứng nhận"},
	}},
	{2, "KH", map[string]any{"spouse_name": "Võ Thị Lan", "spouse_cccd": "048193007777"}, []demoStep{
		{m.ActionForward, "staff.tuphap1", "manager.tuphap", m.StatusProcessing, "Hồ sơ đầy đủ"},
		{m.ActionApprove, "manager.tuphap", "", m.StatusApproved, "Đồng ý đăng ký kết hôn"},
		{m.ActionForward, "manager.tuphap", "staff.tuphap2", "", "Trả kết quả cho công dân"},
		{m.ActionReturnResult, "staff.tuphap2", "", "", "Đã trao giấy chứng nhận kết hôn"},
	}},
	{0, "CTH", map[string]any{"student_name": "Nguyễn Minh Khôi", "current_school": "Tiểu học Kim Đồng", "new_school": "Tiểu học Lê Văn Tám"}, []demoStep{
		{m.ActionReject, "staff.vhxh1", "", m.StatusRejected, "Thiếu xác nhận của trường đang học"},
		{m.ActionReturnResult, "staff.vhxh1", "", "", "Đã trả lại hồ sơ giấy"},
	}},
	{1, "CPXD", map[string]any{"land_address": "Số 3 đường Ven Hồ", "floor_area": 300, "floors": 7}, []demoStep{
		{m.ActionForward, "staff.dothi1", "manager.dothi", m.StatusProcessing, "Trình duyệt"},
		{m.ActionReject, "manager.dothi", "", m.StatusRejected, "Số tầng vượt quy hoạch khu vực"},
	}},
}

var demoNotifications = map[m.StatusCode]struct {
	kind  m.NotificationType
	title string
}{
	m.StatusSupplementRequired: {m.NotificationSupplementRequired, "Hồ sơ cần bổ sung giấy tờ"},
	m.StatusApproved:           {m.NotificationApproved, "Hồ sơ đã được duyệt"},
	m.StatusRejected:           {m.NotificationRejected, "Hồ sơ bị từ chối"},
}

func seedDemoApplications(tx *gorm.DB, org *demoOrganization) error {
	base := time.Date(2026, 10, 20, 1, 0, 0, 0, time.UTC) // 08:00 giờ Việt Nam
	for i, d := range demoApplications {
		citizen, svc := org.citizens[d.citizen], org.services[d.service]
		at := base.AddDate(0, 0, i)

		var seq int64
		if err := tx.Raw("SELECT nextval('" + ApplicationCodeSequence + "')").Scan(&seq).Error; err != nil {
			return err
		}
		app := m.Application{
			Code: m.FormatApplicationCode(at, seq), CitizenID: citizen.ID, ServiceTypeID: svc.ID,
			DepartmentID: svc.DepartmentID, Status: m.StatusReceived, FormData: m.MustJSON(d.formData), SubmittedAt: at,
		}
		if keys := org.assignees[d.service]; len(keys) > 0 {
			app.AssigneeID = &org.staff[keys[0]].ID
		}
		if err := tx.Create(&app).Error; err != nil {
			return err
		}

		histories := []m.ApplicationHistory{{ApplicationID: app.ID, Action: m.ActionSubmit, RecipientID: app.AssigneeID,
			ToStatus: ptr(m.StatusReceived), CreatedAt: at}}
		notifications := []m.Notification{{CitizenID: citizen.ID, ApplicationID: &app.ID, Type: m.NotificationReceived,
			Title: "Hồ sơ " + app.Code + " đã được tiếp nhận", Body: "Hồ sơ " + svc.Name + " của bạn đã được tiếp nhận.", CreatedAt: at}}

		for j, s := range d.steps {
			stepAt := at.Add(time.Duration(j+1) * time.Hour)
			h := m.ApplicationHistory{ApplicationID: app.ID, StaffAccountID: &org.staff[s.by].ID, Action: s.action,
				Note: ptr(s.note), CreatedAt: stepAt}
			if s.to != "" {
				h.RecipientID = &org.staff[s.to].ID
				app.AssigneeID = h.RecipientID
			}
			if s.status != "" && s.status != app.Status {
				h.FromStatus, h.ToStatus = ptr(app.Status), ptr(s.status)
				app.Status = s.status
			}
			switch s.action {
			case m.ActionApprove:
				app.DecidedAt, app.ResultNote = &stepAt, ptr(s.note)
			case m.ActionReject:
				app.DecidedAt, app.RejectionReason = &stepAt, ptr(s.note)
			case m.ActionReturnResult:
				app.ReturnedAt = &stepAt
			}
			if n, ok := demoNotifications[s.status]; ok && h.ToStatus != nil {
				notifications = append(notifications, m.Notification{CitizenID: citizen.ID, ApplicationID: &app.ID,
					Type: n.kind, Title: n.title + " (" + app.Code + ")", Body: s.note, CreatedAt: stepAt})
			}
			histories = append(histories, h)
		}

		if err := tx.Save(&app).Error; err != nil {
			return err
		}
		if err := tx.Create(&histories).Error; err != nil {
			return err
		}
		if err := tx.Create(&notifications).Error; err != nil {
			return err
		}
	}
	return nil
}
