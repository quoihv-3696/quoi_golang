package services

import (
	"log/slog"

	"github.com/awesome-academy/quoi_golang/backend/internal/emailtemplate"
	"github.com/awesome-academy/quoi_golang/backend/internal/mailer"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// AccountEmailer gửi email thông tin đăng nhập (tên đăng nhập, mật khẩu tạm, link đăng nhập) khi super admin tạo
// tài khoản. Đi qua EmailOutbox dùng chung nên không chặn request; lỗi chỉ ghi log. Mật khẩu chỉ nằm trong thân
// email: không vào log, activity log hay DB. Giá trị nil hoặc outbox nil thì không gửi gì.
type AccountEmailer struct {
	outbox *EmailOutbox
	links  appLinks
}

// NewAccountEmailer: outbox nil → không gửi; appBaseURL là APP_BASE_URL đã kiểm (config).
func NewAccountEmailer(outbox *EmailOutbox, appBaseURL string) *AccountEmailer {
	return &AccountEmailer{outbox: outbox, links: appLinks{base: appBaseURL}}
}

const (
	subjectCitizenCreated = "Tài khoản Cổng dịch vụ công của bạn đã được tạo"
	subjectStaffCreated   = "Tài khoản cán bộ Cổng dịch vụ công đã được tạo"
)

// SendCitizenCreated gửi cho công dân: tên đăng nhập là số CCCD. Không có email thì bỏ qua.
func (e *AccountEmailer) SendCitizenCreated(c *models.Citizen, password string) {
	if e == nil {
		return
	}
	e.send("citizen_created", c.ID, subjectCitizenCreated, c.Email, emailtemplate.AccountData{
		FullName: c.FullName, LoginLabel: "Số CCCD", LoginName: c.CitizenIDNumber, Password: password,
		URL: e.links.citizenLogin(),
	})
}

// SendStaffCreated gửi cho cán bộ: tên đăng nhập là email.
func (e *AccountEmailer) SendStaffCreated(s *models.StaffAccount, password string) {
	if e == nil {
		return
	}
	e.send("staff_created", s.ID, subjectStaffCreated, s.Email, emailtemplate.AccountData{
		FullName: s.FullName, LoginLabel: "Email", LoginName: s.Email, Password: password,
		URL: e.links.staffLogin(),
	})
}

func (e *AccountEmailer) send(kind string, accountID uint, subject, to string, data emailtemplate.AccountData) {
	if e == nil || e.outbox == nil || to == "" {
		return
	}
	attrs := []slog.Attr{slog.String("kind", kind), slog.Uint64("account_id", uint64(accountID))}
	html, text, err := emailtemplate.AccountCreated(data)
	if err != nil {
		// Chỉ ghi kind + id: lỗi template không được kéo theo nội dung (có mật khẩu) vào log.
		slog.Error("không dựng được email tài khoản", slog.String("kind", kind), slog.Uint64("account_id", uint64(accountID)), slog.Any("error", err))
		return
	}
	e.outbox.enqueue(emailJob{msg: mailer.Message{To: []string{to}, Subject: subject, Body: text, HTML: html}, attrs: attrs})
}
