package services

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
)

func TestNormalizeChatBody(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		want    string
		invalid bool
	}{
		{"trim đầu cuối", "   xin chào \n", "xin chào", false},
		{"xuống dòng và tab hợp lệ giữa chữ", "dòng 1\ndòng 2\t(tab)", "dòng 1\ndòng 2\t(tab)", false},
		{"emoji nhiều byte: 2000 ký tự = 8000 byte vẫn được", strings.Repeat("😀", 2000), strings.Repeat("😀", 2000), false},
		{"2001 ký tự emoji (8004 byte)", strings.Repeat("😀", 2001), "", true},
		{"đủ 2000 ký tự", strings.Repeat("a", 2000), strings.Repeat("a", 2000), false},
		{"2001 ký tự", strings.Repeat("a", 2001), "", true},
		{"chữ có dấu 2000 ký tự (3 byte) được", strings.Repeat("ệ", 2000), strings.Repeat("ệ", 2000), false},
		{"2001 ký tự có dấu", strings.Repeat("ệ", 2001), "", true},
		{"rỗng", "", "", true},
		{"chỉ khoảng trắng và xuống dòng", " \n\t 　", "", true},
		{"NUL", "a\x00b", "", true},
		{"ký tự điều khiển BEL", "a\x07", "", true},
		{"DEL", "a\x7f", "", true},
		{"CR", "a\r\nb", "", true},
		{"bidi RLO U+202E", "abc\u202edef", "", true},
		{"bidi ở cuối không bị trim mất", "abc\u202e", "", true},
		{"bidi U+202A", "\u202aabc", "", true},
		{"bidi isolate U+2066", "a\u2066b", "", true},
		{"bidi isolate U+2069", "a\u2069b", "", true},
		{"LRM U+200E", "a\u200eb", "", true},
		{"RLM U+200F", "a\u200fb", "", true},
		{"Arabic letter mark U+061C", "a\u061cb", "", true},
		{"line separator U+2028", "a\u2028b", "", true},
		{"paragraph separator U+2029", "a\u2029b", "", true},
		{"ZWJ trong emoji gia đình vẫn hợp lệ", "👨\u200d👩\u200d👧", "👨\u200d👩\u200d👧", false},
		{"ZWNJ hợp lệ", "a\u200cb", "a\u200cb", false},
		{"UTF-8 hỏng", "a\xffb", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeChatBody(tc.in)
			if tc.invalid {
				var ae *apperr.Error
				if !errors.As(err, &ae) || ae.Status != http.StatusUnprocessableEntity || ae.Fields["body"] == "" {
					t.Fatalf("err = %v; muốn 422 ở ô body", err)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Errorf("= %q, %v; muốn %q", got, err, tc.want)
			}
		})
	}
}
