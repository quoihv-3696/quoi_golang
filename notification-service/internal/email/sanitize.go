package email

import (
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/awesome-academy/quoi_golang/events"
)

// validatePayload kiểm các trường sẽ đi vào email và email_deliveries: NUL / UTF-8 hỏng không lưu được vào cột text của
// Postgres, tiêu đề rỗng thì email vô nghĩa. Phải chặn TRƯỚC khi gửi SMTP: nếu để DB từ chối sau khi đã gửi thì mỗi lần
// giao lại lại gửi thêm một email thật. Lỗi chỉ nêu tên trường, không kèm giá trị (có dữ liệu cá nhân).
func validatePayload(p events.NotificationCreated) error {
	if strings.TrimSpace(p.Title) == "" {
		return errors.New("tiêu đề rỗng")
	}
	fields := []struct{ name, value string }{
		{"title", p.Title}, {"body", p.Body}, {"to", p.Email.To}, {"full_name", p.Email.FullName},
		{"code", p.Application.Code}, {"url", p.Email.URL},
	}
	for _, f := range fields {
		if strings.ContainsRune(f.value, 0) {
			return fmt.Errorf("trường %s chứa byte NUL", f.name)
		}
		if !utf8.ValidString(f.value) {
			return fmt.Errorf("trường %s không phải UTF-8 hợp lệ", f.name)
		}
	}
	return nil
}

// permanentDBError: lỗi Postgres lớp 22 (data exception) hoặc 23 (integrity constraint violation) là lỗi của dữ liệu, thử
// lại bao nhiêu lần cũng vậy → park thay vì requeue vô hạn như lỗi hạ tầng. Trả kèm SQLSTATE để ghi lý do.
func permanentDBError(err error) (sqlState string, ok bool) {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || len(pgErr.Code) < 2 {
		return "", false
	}
	class := pgErr.Code[:2]
	return pgErr.Code, class == "22" || class == "23"
}

// redactedMarker thay địa chỉ người nhận trong văn bản lỗi.
const redactedMarker = "[địa-chỉ-đã-ẩn]"

// redactAddress xóa địa chỉ người nhận (nguyên chuỗi "Tên <email>" lẫn phần email thuần, không phân biệt hoa thường) khỏi
// văn bản lỗi: SMTP server hay lặp lại địa chỉ trong phản hồi (vd. "550 <a@b>: rejected") mà lỗi này đi vào log,
// email_deliveries.last_error và x-park-reason.
func redactAddress(text, to string) string {
	needles := []string{to}
	if parsed, err := mail.ParseAddress(to); err == nil {
		needles = append(needles, parsed.Address)
	}
	for _, n := range needles {
		if n = strings.TrimSpace(n); n != "" {
			text = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(n)).ReplaceAllLiteralString(text, redactedMarker)
		}
	}
	return text
}
