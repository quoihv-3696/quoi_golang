package mailer

import (
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"
	"time"
)

func testFrom() *mail.Address {
	return &mail.Address{Name: "Dịch vụ công", Address: "no-reply@dvc.local"}
}

func parseBuilt(t *testing.T, m Message) *mail.Message {
	t.Helper()
	raw, err := buildMessage(testFrom(), time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC), m)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func decodeQP(t *testing.T, r io.Reader) string {
	t.Helper()
	b, err := io.ReadAll(quotedprintable.NewReader(r))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

func TestBuildMessage_MultipartAlternativeTextThenHTML(t *testing.T) {
	m := Message{To: []string{"an@example.com"}, Subject: "Hồ sơ HS-1 đã được duyệt",
		Body: "Xin chào An,\nXem hồ sơ: http://localhost:3000/applications/HS-1\n", HTML: `<p>Xin chào An</p><a href="http://localhost:3000/applications/HS-1">Xem hồ sơ</a>`}
	parsed := parseBuilt(t, m)

	mediaType, params, err := mime.ParseMediaType(parsed.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/alternative" || params["boundary"] == "" {
		t.Fatalf("Content-Type = %q (%v), muốn multipart/alternative có boundary", parsed.Header.Get("Content-Type"), err)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
	if err != nil || subject != m.Subject {
		t.Errorf("Subject = %q (%v), muốn %q", subject, err, m.Subject)
	}

	mr := multipart.NewReader(parsed.Body, params["boundary"])
	var types, bodies []string
	for {
		part, err := mr.NextRawPart() // giữ nguyên quoted-printable để tự giải mã
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		types = append(types, part.Header.Get("Content-Type"))
		if enc := part.Header.Get("Content-Transfer-Encoding"); enc != "quoted-printable" {
			t.Errorf("Content-Transfer-Encoding = %q", enc)
		}
		bodies = append(bodies, decodeQP(t, part))
	}
	if len(types) != 2 || types[0] != "text/plain; charset=UTF-8" || types[1] != "text/html; charset=UTF-8" {
		t.Fatalf("các phần = %q, muốn text/plain rồi text/html", types)
	}
	if bodies[0] != m.Body || bodies[1] != m.HTML {
		t.Errorf("nội dung sau giải mã = %q, muốn text %q và html %q", bodies, m.Body, m.HTML)
	}
}

func TestBuildMessage_EmptyHTMLStaysSinglePart(t *testing.T) {
	parsed := parseBuilt(t, Message{To: []string{"an@example.com"}, Subject: "x", Body: "Chào bạn"})
	if ct := parsed.Header.Get("Content-Type"); ct != "text/plain; charset=UTF-8" {
		t.Fatalf("Content-Type = %q, muốn text/plain một phần", ct)
	}
	if got := decodeQP(t, parsed.Body); strings.TrimSpace(got) != "Chào bạn" {
		t.Errorf("body = %q", got)
	}
}

func TestBuildMessage_RejectsBadRecipient(t *testing.T) {
	for _, to := range []string{"not an address", "an@example.com\r\nBcc: x@y.z"} {
		if _, err := buildMessage(testFrom(), time.Now(), Message{To: []string{to}, Body: "b", HTML: "<p>b</p>"}); err == nil {
			t.Errorf("To=%q: muốn lỗi", to)
		}
	}
}

func TestBuildMessage_MessageIDHeader(t *testing.T) {
	m := parseBuilt(t, Message{To: []string{"a@b.vn"}, Subject: "S", Body: "B", MessageID: "<ev-1@dvc.local>"})
	if got := m.Header.Get("Message-ID"); got != "<ev-1@dvc.local>" {
		t.Fatalf("Message-ID = %q", got)
	}
	if m := parseBuilt(t, Message{To: []string{"a@b.vn"}, Subject: "S", Body: "B"}); m.Header.Get("Message-ID") != "" {
		t.Fatal("không đặt MessageID thì không có header Message-ID")
	}
}

// Message-ID sai dạng hoặc chứa CR / LF (chèn header) bị từ chối trước khi gửi.
func TestBuildMessage_RejectsBadMessageID(t *testing.T) {
	for _, id := range []string{"ev-1@dvc.local", "<ev-1>", "<a@b>\r\nBcc: x@y.vn", "<a b@c.d>", "<@c.d>", "<a@>", "<a@b@c>"} {
		if _, err := buildMessage(testFrom(), time.Now(), Message{To: []string{"a@b.vn"}, Subject: "S", Body: "B", MessageID: id}); err == nil {
			t.Errorf("MessageID %q phải bị từ chối", id)
		}
	}
}

// Tiêu đề có CR / LF vẫn chỉ là một header (Q-encoding mã hóa ký tự điều khiển), không chèn được header khác.
func TestBuildMessage_SubjectCRLFCannotInjectHeader(t *testing.T) {
	m := parseBuilt(t, Message{To: []string{"a@b.vn"}, Subject: "Hồ sơ\r\nBcc: x@y.vn", Body: "B"})
	if m.Header.Get("Bcc") != "" {
		t.Fatal("CR/LF trong tiêu đề chèn được header Bcc")
	}
}
