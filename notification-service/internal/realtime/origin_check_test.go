package realtime_test

import (
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/notification-service/internal/realtime"
)

func TestParseAllowedOrigins_Valid(t *testing.T) {
	got, err := realtime.ParseAllowedOrigins(" http://localhost:3000, HTTPS://App.Gov.vn:443,http://[::1]:3000,https://a.b:8443 ,")
	if err != nil {
		t.Fatal(err)
	}
	want := "http://localhost:3000|https://app.gov.vn|http://[::1]:3000|https://a.b:8443"
	if strings.Join(got, "|") != want {
		t.Fatalf("got %v; muốn %s", got, want)
	}
}

func TestParseAllowedOrigins_Invalid(t *testing.T) {
	for _, raw := range []string{"", "  ", ",", "*", "http://a,*", "https://*.example.com", "http://x/path", "http://x/", "ftp://x",
		"localhost:3000", "//x", "http://", "http://x?a=1", "http://x#f", "http://u:p@x", "javascript:alert(1)"} {
		if got, err := realtime.ParseAllowedOrigins(raw); err == nil {
			t.Errorf("%q được nhận (%v); muốn lỗi", raw, got)
		}
	}
}
