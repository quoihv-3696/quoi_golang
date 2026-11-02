package storage

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSanitizeFileName(t *testing.T) {
	long := strings.Repeat("ạ", 300)
	cases := []struct{ name, in, want string }{
		{"tên thường", "to-khai.pdf", "to-khai.pdf"},
		{"bỏ thư mục Unix", "../../etc/passwd.pdf", "passwd.pdf"},
		{"bỏ thư mục Windows", `C:\scan\nha.png`, "nha.png"},
		{"bỏ ký tự điều khiển và NUL", "a\x00b\r\nc.pdf", "abc.pdf"},
		{"bỏ UTF-8 hỏng", "a\xffb.pdf", "ab.pdf"},
		{"rỗng", "", "tep.pdf"},
		{"chỉ khoảng trắng", "  \t ", "tep.pdf"},
		{"chỉ dấu chấm", "..", "tep.pdf"},
		{"chỉ gồm ký tự điều khiển", "\x00\x01", "tep.pdf"},
		{"bỏ ký tự đảo chiều và zero-width", "invoice\u202egnp.pdf\u200b", "invoicegnp.pdf"},
		{"chỉ còn đuôi", ".pdf", "tep.pdf"},
		{"chỉ byte hỏng và đuôi", "\xff\xfe\xfd.pdf", "tep.pdf"},
		{"cắt tên dài giữ đuôi", long + ".pdf", strings.Repeat("ạ", 251) + ".pdf"},
		{"cắt tên dài không đuôi", long, strings.Repeat("ạ", 255)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := sanitizeFileName(tc.in, ".pdf")
			if got != tc.want || !utf8.ValidString(got) || utf8.RuneCountInString(got) > maxFileNameRunes {
				t.Errorf("sanitizeFileName(%q) = %q (%d ký tự), muốn %q", tc.in, got, utf8.RuneCountInString(got), tc.want)
			}
		})
	}
	veryLongExt := "a." + strings.Repeat("x", 400)
	if got := sanitizeFileName(veryLongExt, ".pdf"); utf8.RuneCountInString(got) != maxFileNameRunes {
		t.Errorf("tên có đuôi quá dài cắt còn %d ký tự, muốn %d", utf8.RuneCountInString(got), maxFileNameRunes)
	}
}
