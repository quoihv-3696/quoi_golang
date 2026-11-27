package mailer

import (
	"bytes"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"strings"
	"time"
)

// buildMessage dựng email theo RFC 5322: tiêu đề mã hóa UTF-8, thân quoted-printable để giữ tiếng Việt.
// HTML rỗng → một phần text/plain; có HTML → multipart/alternative (text/plain rồi text/html: client ưu tiên
// phần cuối mà nó hiển thị được).
func buildMessage(from *mail.Address, now time.Time, m Message) ([]byte, error) {
	for i, addr := range m.To {
		if _, err := mail.ParseAddress(addr); err != nil || strings.ContainsAny(addr, "\r\n") {
			return nil, fmt.Errorf("địa chỉ người nhận thứ %d không hợp lệ", i+1) // không kèm địa chỉ (dữ liệu cá nhân)
		}
	}
	if m.MessageID != "" && !validMessageID(m.MessageID) {
		return nil, fmt.Errorf("Message-ID không hợp lệ: %q", m.MessageID)
	}
	headers := []string{
		"From: " + from.String(),
		"To: " + strings.Join(m.To, ", "),
		"Subject: " + mime.QEncoding.Encode("utf-8", m.Subject),
		"Date: " + now.Format(time.RFC1123Z),
		"MIME-Version: 1.0",
	}
	if m.MessageID != "" {
		headers = append(headers, "Message-ID: "+m.MessageID)
	}
	var buf bytes.Buffer
	if m.HTML == "" {
		headers = append(headers, "Content-Type: text/plain; charset=UTF-8", "Content-Transfer-Encoding: quoted-printable")
		buf.WriteString(strings.Join(headers, "\r\n") + "\r\n\r\n")
		if err := writeQP(&buf, m.Body); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}

	var body bytes.Buffer
	mw := multipart.NewWriter(&body) // boundary ngẫu nhiên, không lấy từ dữ liệu người dùng
	for _, part := range []struct{ contentType, content string }{
		{"text/plain", m.Body}, {"text/html", m.HTML},
	} {
		pw, err := mw.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {part.contentType + "; charset=UTF-8"},
			"Content-Transfer-Encoding": {"quoted-printable"},
		})
		if err != nil {
			return nil, err
		}
		if err := writeQP(pw, part.content); err != nil {
			return nil, err
		}
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}
	headers = append(headers, "Content-Type: multipart/alternative; boundary="+mw.Boundary())
	buf.WriteString(strings.Join(headers, "\r\n") + "\r\n\r\n")
	buf.Write(body.Bytes())
	return buf.Bytes(), nil
}

func writeQP(w io.Writer, s string) error {
	qp := quotedprintable.NewWriter(w)
	if _, err := qp.Write([]byte(s)); err != nil {
		return err
	}
	return qp.Close()
}

// validMessageID: "<phần-trái@phần-phải>", chỉ ký tự in được, không khoảng trắng / CR / LF (chặn chèn header).
func validMessageID(id string) bool {
	if len(id) < 5 || len(id) > 250 || id[0] != '<' || id[len(id)-1] != '>' || strings.Count(id, "@") != 1 {
		return false
	}
	for _, r := range id[1 : len(id)-1] {
		if r <= ' ' || r > '~' || r == '<' || r == '>' {
			return false
		}
	}
	at := strings.IndexByte(id, '@')
	return at > 1 && at < len(id)-2
}

// ValidMessageIDDomain kiểm domain có dựng được Message-ID hợp lệ dạng "<uuid@domain>" (cùng luật Send áp dụng) không.
// Domain sai (unicode, khoảng trắng, "@"...) làm MỌI email bị từ chối nên cần chặn lúc cấu hình.
func ValidMessageIDDomain(domain string) bool {
	return validMessageID("<00000000-0000-0000-0000-000000000000@" + domain + ">")
}
