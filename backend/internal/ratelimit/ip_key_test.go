package ratelimit_test

import (
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/ratelimit"
)

// IPv6 đếm theo /64: đổi địa chỉ trong cùng dải không né được giới hạn; IPv4-mapped gộp với IPv4.
func TestIPKey(t *testing.T) {
	cases := map[string]string{
		"203.0.113.7":                   "203.0.113.7",
		"::ffff:203.0.113.7":            "203.0.113.7",
		"2001:db8:1:2:aaaa:bbbb:cccc:1": "2001:db8:1:2::/64",
		"2001:db8:1:2::ffff":            "2001:db8:1:2::/64",
		"2001:db8:1:3::1":               "2001:db8:1:3::/64",
		"fe80::1%en0":                   "fe80::/64",
		"::1":                           "::/64",
		"không-phải-ip":                 "không-phải-ip",
	}
	for in, want := range cases {
		if got := ratelimit.IPKey(in); got != want {
			t.Errorf("IPKey(%q) = %q, muốn %q", in, got, want)
		}
	}
}

func TestHashSubject(t *testing.T) {
	a, b := ratelimit.HashSubject("admin@dvc.local"), ratelimit.HashSubject("Admin@dvc.local")
	if len(a) != 64 || a == b || a != ratelimit.HashSubject("admin@dvc.local") {
		t.Errorf("HashSubject: %q / %q; muốn sha256 hex ổn định, phân biệt hoa thường (nơi gọi tự chuẩn hóa)", a, b)
	}
}
