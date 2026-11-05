package csvio_test

import (
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/csvio"
)

func TestSanitize(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"abc", "abc"},
		{"=SUM(A1)", "'=SUM(A1)"},
		{"+84", "'+84"},
		{"-1", "'-1"},
		{"@cmd", "'@cmd"},
		{"\tx", "'\tx"},
		{"\rx", "'\rx"},
		{"a=b", "a=b"},
		{"'abc", "'abc"},
		{"'=x", "''=x"},
	}
	for _, tc := range cases {
		if got := csvio.Sanitize(tc.in); got != tc.want {
			t.Errorf("Sanitize(%q) = %q; muốn %q", tc.in, got, tc.want)
		}
	}
}

func TestUnsanitize(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"'", "'"},
		{"'abc", "'abc"},
		{"'=x", "=x"},
		{"'+1", "+1"},
		{"'''", "'''"},
		{"''=x", "'=x"},
		{"abc", "abc"},
	}
	for _, tc := range cases {
		if got := csvio.Unsanitize(tc.in); got != tc.want {
			t.Errorf("Unsanitize(%q) = %q; muốn %q", tc.in, got, tc.want)
		}
	}
}

func TestSanitize_RoundTrip(t *testing.T) {
	for _, x := range []string{"", "abc", "=1+1", "+84901234567", "-5", "@a", "\tx", "\rx", "'abc", "'=x", "''=x", "'", "'+1", "a'=", "Nguyễn Văn A", "'\tq"} {
		if got := csvio.Unsanitize(csvio.Sanitize(x)); got != x {
			t.Errorf("Unsanitize(Sanitize(%q)) = %q", x, got)
		}
	}
}

func TestExcelText(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"0123456789", `="0123456789"`},
		{"0", `="0"`},
		{"12a", "12a"},
		{"+84", "+84"},
		{"1 2", "1 2"},
		{"١٢٣", "١٢٣"},
	}
	for _, tc := range cases {
		if got := csvio.ExcelText(tc.in); got != tc.want {
			t.Errorf("ExcelText(%q) = %q; muốn %q", tc.in, got, tc.want)
		}
	}
}

func TestUnwrapExcelText(t *testing.T) {
	cases := []struct{ in, want string }{
		{`="0123"`, "0123"},
		{`=""`, ""},
		{`="abc"`, "abc"},
		{`=`, "="},
		{`="0123`, `="0123`},
		{"0123", "0123"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := csvio.UnwrapExcelText(tc.in); got != tc.want {
			t.Errorf("UnwrapExcelText(%q) = %q; muốn %q", tc.in, got, tc.want)
		}
	}
	for _, s := range []string{"0123", "9", "0000000000"} {
		if got := csvio.UnwrapExcelText(csvio.ExcelText(s)); got != s {
			t.Errorf("round-trip ExcelText %q = %q", s, got)
		}
	}
}
