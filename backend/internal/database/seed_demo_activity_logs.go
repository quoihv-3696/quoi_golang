package database

import (
	"time"

	"gorm.io/gorm"

	m "github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// demoActivityLog là một dòng nhật ký cũ; staff / citizen chọn người thực hiện (rỗng / -1 = không có, vd. đăng nhập sai).
type demoActivityLog struct {
	daysAgo     int
	action      string
	staff       string
	citizen     int
	description string
}

// Nhật ký demo cũ hơn 30 ngày (mốc tối thiểu được xóa) để thử "Xóa log cũ" ngay trên DB mới; log của thao tác thật
// do service tự ghi.
var demoActivityLogs = []demoActivityLog{
	{90, m.ActionAuthLogin, "manager.tuphap", -1, "Cán bộ đăng nhập trang quản trị"},
	{75, m.ActionAuthLogin, "", 0, "Công dân đăng nhập"},
	{75, m.ActionAuthLogout, "", 0, "Công dân đăng xuất"},
	{60, m.ActionAuthLoginFailed, "", -1, "Đăng nhập thất bại: sai mật khẩu"},
	{45, m.ActionAuthLogin, "staff.tuphap1", -1, "Cán bộ đăng nhập trang quản trị"},
	{40, m.ActionAuthPasswordChange, "staff.tuphap1", -1, "Tự đổi mật khẩu"},
	{35, m.ActionAuthLogout, "staff.tuphap1", -1, "Cán bộ đăng xuất"},
}

func seedDemoActivityLogs(tx *gorm.DB, org *demoOrganization, now time.Time) error {
	logs := make([]m.ActivityLog, 0, len(demoActivityLogs))
	for _, d := range demoActivityLogs {
		l := m.ActivityLog{Action: d.action, Description: d.description, IPAddress: ptr("203.0.113.25"),
			CreatedAt: now.AddDate(0, 0, -d.daysAgo)}
		switch {
		case d.staff != "":
			s := org.staff[d.staff]
			l.ActorType, l.ActorID, l.ActorName = ptr(m.ActorStaff), &s.ID, &s.FullName
			l.EntityType, l.EntityID = ptr(m.EntityStaffAccount), &s.ID
		case d.citizen >= 0:
			c := org.citizens[d.citizen]
			l.ActorType, l.ActorID, l.ActorName = ptr(m.ActorCitizen), &c.ID, &c.FullName
			l.EntityType, l.EntityID = ptr(m.EntityCitizen), &c.ID
		default:
			l.EntityType, l.EntityID = ptr(m.EntityStaffAccount), &org.staff["staff.congan1"].ID
		}
		logs = append(logs, l)
	}
	return tx.Create(&logs).Error
}
