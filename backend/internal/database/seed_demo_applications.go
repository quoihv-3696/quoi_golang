package database

import (
	"encoding/json"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/formschema"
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

// Hồ sơ demo đủ 5 trạng thái; form_data chỉ gồm các trường không phải file (tệp nộp kèm do phase 12 lưu).
var demoApplications = []demoApplication{
	{0, "TP-KHAISINH", map[string]any{"child_name": "Nguyễn Văn Bảo", "birth_date": "2026-10-01", "gender": "Nam", "birth_place": "Bệnh viện Phụ sản Hà Nội"}, nil},
	{1, "TP-KHAITU", map[string]any{"deceased_name": "Phạm Văn Đức", "death_date": "2026-10-10", "relationship": "Con"}, []demoStep{
		{m.ActionForward, "staff.tuphap1", "staff.tuphap2", m.StatusProcessing, "Nhờ kiểm tra giấy báo tử"},
	}},
	{2, "TP-KHAISINH", map[string]any{"child_name": "Lê Gia Hân", "birth_date": "2026-09-20", "gender": "Nữ", "birth_place": "Bệnh viện Đà Nẵng"}, []demoStep{
		{m.ActionRequestSupplement, "staff.tuphap1", "", m.StatusSupplementRequired, "Bổ sung bản sao giấy chứng sinh"},
	}},
	{0, "CT-TT", map[string]any{"address": "Số 8 ngõ 15 Trần Phú", "household_head": "Nguyễn Văn An", "commitment": true}, []demoStep{
		{m.ActionForward, "staff.congan1", "manager.congan", m.StatusProcessing, "Hồ sơ hợp lệ, trình trưởng phòng duyệt"},
	}},
	{1, "CT-TAMTRU", map[string]any{"address": "Số 12 Nguyễn Trãi", "until": "2027-04-30"}, []demoStep{
		{m.ActionForward, "staff.congan1", "manager.congan", m.StatusProcessing, "Đã xác minh chỗ ở"},
		{m.ActionApprove, "manager.congan", "", m.StatusApproved, "Đủ điều kiện đăng ký tạm trú"},
	}},
	{2, "TP-KHAITU", map[string]any{"deceased_name": "Võ Thị Lan", "death_date": "2026-10-05", "relationship": "Chồng"}, []demoStep{
		{m.ActionForward, "staff.tuphap1", "manager.tuphap", m.StatusProcessing, "Hồ sơ đầy đủ"},
		{m.ActionApprove, "manager.tuphap", "", m.StatusApproved, "Đồng ý đăng ký khai tử"},
		{m.ActionForward, "manager.tuphap", "staff.tuphap2", "", "Trả kết quả cho công dân"},
		{m.ActionReturnResult, "staff.tuphap2", "", "", "Đã trao trích lục khai tử"},
	}},
	{0, "EVN-CAPMOI", map[string]any{"address": "Số 5 Hàng Bài", "purpose": "Sinh hoạt"}, []demoStep{
		{m.ActionReject, "staff.dienluc1", "", m.StatusRejected, "Thiếu giấy tờ chứng minh chỗ ở"},
		{m.ActionReturnResult, "staff.dienluc1", "", "", "Đã trả lại hồ sơ giấy"},
	}},
	{1, "CT-TT", map[string]any{"address": "Số 3 đường Ven Hồ", "household_head": "Trần Thị Bình", "commitment": true}, []demoStep{
		{m.ActionForward, "staff.congan1", "manager.congan", m.StatusProcessing, "Trình duyệt"},
		{m.ActionReject, "manager.congan", "", m.StatusRejected, "Chỗ ở chưa đủ điều kiện đăng ký thường trú"},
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

// activeFormFields là bản chụp trường đang bật của dịch vụ, giống bản chụp lúc công dân nộp qua API.
func activeFormFields(raw m.JSON) (m.JSON, error) {
	var fields []formschema.Field
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	active := []formschema.Field{}
	for _, f := range fields {
		if f.IsActive() {
			active = append(active, f)
		}
	}
	return m.MustJSON(active), nil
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
		snapshot, err := activeFormFields(svc.FormFields)
		if err != nil {
			return err
		}
		app := m.Application{
			Code: m.FormatApplicationCode(at, seq), CitizenID: citizen.ID, ServiceTypeID: svc.ID,
			DepartmentID: svc.DepartmentID, Status: m.StatusReceived, FormData: m.MustJSON(d.formData),
			FormFields: snapshot, SubmittedAt: at,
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
