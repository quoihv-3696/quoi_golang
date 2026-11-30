package email

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/emailtemplate"
)

const (
	digestTemplateName  = "digest"
	digestRunDateLayout = "2006-01-02"
)

// digestJob dựng job cho digest.created: email tới manager, KHÔNG phát notification.emailed (digest không gắn với
// thông báo nào để đánh dấu emailed_at). Bản trùng của digest đã gửi thì không làm gì.
func (c *Consumer) digestJob(env events.Envelope) (job, error) {
	var p events.DigestCreated
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		return job{env: env}, fmt.Errorf("payload hỏng: %w", err)
	}
	return job{
		env:       env,
		build:     func() (outgoing, error) { return buildDigest(p) },
		duplicate: func(context.Context) error { return nil },
	}, nil
}

func buildDigest(p events.DigestCreated) (outgoing, error) {
	runDate, err := validateDigest(p)
	if err != nil {
		return outgoing{}, fmt.Errorf("nội dung event không hợp lệ: %w", err)
	}
	items := make([]emailtemplate.DigestItemData, 0, len(p.Items))
	for _, it := range p.Items {
		items = append(items, emailtemplate.DigestItemData{Code: it.Code, URL: it.URL, ServiceName: it.ServiceName,
			StatusName: it.StatusName, AssigneeName: it.AssigneeName, LastActivityAt: it.LastActivityAt, DaysStale: it.DaysStale})
	}
	html, text, err := emailtemplate.Digest(emailtemplate.DigestData{
		FullName: p.Manager.FullName, DepartmentName: p.DepartmentName, RunDate: runDate, StaleDays: p.StaleDays,
		Total: p.Total, ListURL: p.ListURL, Items: items,
	})
	if err != nil {
		return outgoing{}, fmt.Errorf("render email lỗi: %w", err)
	}
	subject := fmt.Sprintf("Hồ sơ tồn đọng ngày %s: %d hồ sơ", emailtemplate.FormatDigestDate(runDate), p.Total)
	return outgoing{Template: digestTemplateName, To: p.Manager.Email, Subject: subject, HTML: html, Text: text}, nil
}

// validateDigest kiểm digest TRƯỚC khi gửi SMTP (cùng lý do với validatePayload) và trả ngày chạy đã parse. Lỗi chỉ nêu
// tên trường, không kèm giá trị (có dữ liệu cá nhân).
func validateDigest(p events.DigestCreated) (time.Time, error) {
	runDate, err := time.Parse(digestRunDateLayout, p.RunDate)
	if err != nil {
		return time.Time{}, errors.New("run_date không đúng dạng yyyy-mm-dd")
	}
	if _, err := mail.ParseAddress(p.Manager.Email); err != nil {
		return time.Time{}, errors.New("email manager không hợp lệ")
	}
	if len(p.Items) < 1 || len(p.Items) > events.DigestMaxItems {
		return time.Time{}, fmt.Errorf("số dòng items %d ngoài khoảng 1..%d", len(p.Items), events.DigestMaxItems)
	}
	if p.Total < len(p.Items) {
		return time.Time{}, errors.New("total nhỏ hơn số dòng items")
	}
	if strings.TrimSpace(p.ListURL) == "" {
		return time.Time{}, errors.New("list_url rỗng")
	}
	type field struct{ name, value string }
	fields := []field{
		{"manager.email", p.Manager.Email}, {"manager.full_name", p.Manager.FullName},
		{"department_name", p.DepartmentName}, {"list_url", p.ListURL},
	}
	for i, it := range p.Items {
		if strings.TrimSpace(it.URL) == "" {
			return time.Time{}, fmt.Errorf("items[%d].url rỗng", i)
		}
		pre := fmt.Sprintf("items[%d].", i)
		fields = append(fields, field{pre + "code", it.Code}, field{pre + "service_name", it.ServiceName},
			field{pre + "status_name", it.StatusName}, field{pre + "assignee_name", it.AssigneeName}, field{pre + "url", it.URL})
	}
	for _, f := range fields {
		if strings.ContainsRune(f.value, 0) {
			return time.Time{}, fmt.Errorf("trường %s chứa byte NUL", f.name)
		}
		if !utf8.ValidString(f.value) {
			return time.Time{}, fmt.Errorf("trường %s không phải UTF-8 hợp lệ", f.name)
		}
	}
	return runDate, nil
}
