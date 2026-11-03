package handlers

import (
	"strings"
	"testing"
)

func TestAttachmentDisposition(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"ASCII thường", "to-khai.pdf", `attachment; filename="to-khai.pdf"; filename*=UTF-8''to-khai.pdf`},
		{"tiếng Việt", "Tờ khai.pdf", `attachment; filename="T_ khai.pdf"; filename*=UTF-8''T%E1%BB%9D%20khai.pdf`},
		{"dấu nháy và gạch chéo ngược", `a"b\c.pdf`, `attachment; filename="a_b_c.pdf"; filename*=UTF-8''a%22b%5Cc.pdf`},
		{"dấu phần trăm", "100%.pdf", `attachment; filename="100_.pdf"; filename*=UTF-8''100%25.pdf`},
		{"CRLF không chèn được header", "a\r\nX-Evil: 1.pdf", `attachment; filename="a__X-Evil: 1.pdf"; filename*=UTF-8''a%0D%0AX-Evil%3A%201.pdf`},
		{"UTF-8 hỏng", "a\xffb.pdf", `attachment; filename="a_b.pdf"; filename*=UTF-8''a_b.pdf`},
		{"toàn ký tự bị thay", "ềề", `attachment; filename="download"; filename*=UTF-8''%E1%BB%81%E1%BB%81`},
		{"rỗng", "", `attachment; filename="download"; filename*=UTF-8''`},
	}
	for _, c := range cases {
		if got := attachmentDisposition(c.in); got != c.want {
			t.Errorf("%s: %q\n muốn %q", c.name, got, c.want)
		}
	}
}

func TestAttachmentDisposition_NeverContainsControlCharacters(t *testing.T) {
	got := attachmentDisposition("x\r\n\x00\t\x7f\"\\ y.pdf")
	if strings.ContainsAny(got, "\r\n\x00\t\x7f") || strings.Count(got, `"`) != 2 {
		t.Errorf("header không an toàn: %q", got)
	}
}
