package email

import (
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/awesome-academy/quoi_golang/events"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq/rabbittest"
)

func validPayload() events.NotificationCreated {
	return events.NotificationCreated{
		Title: "Hồ sơ HS-001 đã được duyệt", Body: "Nội dung",
		Application: events.ApplicationRef{Code: "HS-001"},
		Email:       &events.EmailDelivery{Deliver: true, To: "a@example.com", FullName: "Nguyễn Văn A", URL: "http://x/y"},
	}
}

func TestValidatePayload(t *testing.T) {
	if err := validatePayload(validPayload()); err != nil {
		t.Fatalf("payload hợp lệ bị từ chối: %v", err)
	}
	mutations := map[string]func(*events.NotificationCreated){
		"title rỗng":            func(p *events.NotificationCreated) { p.Title = "  " },
		"NUL trong title":       func(p *events.NotificationCreated) { p.Title = "a\x00b" },
		"NUL trong body":        func(p *events.NotificationCreated) { p.Body = "\x00" },
		"NUL trong to":          func(p *events.NotificationCreated) { p.Email.To = "a\x00@example.com" },
		"NUL trong full_name":   func(p *events.NotificationCreated) { p.Email.FullName = "\x00" },
		"NUL trong code":        func(p *events.NotificationCreated) { p.Application.Code = "\x00" },
		"NUL trong url":         func(p *events.NotificationCreated) { p.Email.URL = "http://\x00" },
		"UTF-8 hỏng trong body": func(p *events.NotificationCreated) { p.Body = "ok\xff\xfe" },
		"UTF-8 hỏng trong url":  func(p *events.NotificationCreated) { p.Email.URL = "http://\xc3" },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			p := validPayload()
			mutate(&p)
			err := validatePayload(p)
			if err == nil {
				t.Fatal("muốn lỗi")
			}
			if strings.Contains(err.Error(), "example.com") || strings.Contains(err.Error(), "Nguyễn") {
				t.Fatalf("lỗi không được chứa giá trị trường: %v", err)
			}
		})
	}
}

func TestPermanentDBError(t *testing.T) {
	for code, want := range map[string]bool{
		"22021": true, "22001": true, "23514": true, "23505": true, // data exception / integrity
		"08006": false, "40001": false, "53300": false, "57P01": false, // kết nối / serialization / hết tài nguyên / shutdown
	} {
		wrapped := fmt.Errorf("ghi: %w", &pgconn.PgError{Code: code})
		got, ok := permanentDBError(wrapped)
		if ok != want || (ok && got != code) {
			t.Errorf("code %s: permanent=%v (%q); muốn %v", code, ok, got, want)
		}
	}
	if _, ok := permanentDBError(errors.New("connection reset")); ok {
		t.Error("lỗi không phải PgError không được coi là vĩnh viễn")
	}
	if _, ok := permanentDBError(nil); ok {
		t.Error("nil không phải lỗi vĩnh viễn")
	}
}

func TestRedactAddress(t *testing.T) {
	cases := []struct{ name, text, to, want string }{
		{"địa chỉ thuần", "550 <a@b.vn>: rejected", "a@b.vn", "550 <" + redactedMarker + ">: rejected"},
		{"không phân biệt hoa thường", "550 A@B.VN unknown", "a@b.vn", "550 " + redactedMarker + " unknown"},
		{"dạng Tên <email>", "no such user Lan <lan@b.vn>", "Lan <lan@b.vn>", "no such user " + redactedMarker},
		{"tên hiển thị + chỉ phần email trong phản hồi", "550 lan@b.vn", "Lan <lan@b.vn>", "550 " + redactedMarker},
		{"ký tự regex trong địa chỉ", "bad a+b.c@x.vn / a-b-c@x.vn", "a+b.c@x.vn", "bad " + redactedMarker + " / a-b-c@x.vn"},
		{"nhiều lần xuất hiện", "a@b.vn a@b.vn", "a@b.vn", redactedMarker + " " + redactedMarker},
		{"không có địa chỉ", "421 busy", "a@b.vn", "421 busy"},
		{"to rỗng không làm hỏng văn bản", "421 busy", "", "421 busy"},
	}
	for _, tc := range cases {
		if got := redactAddress(tc.text, tc.to); got != tc.want {
			t.Errorf("%s: %q; muốn %q", tc.name, got, tc.want)
		}
	}
}

// Cắt ở 500 byte rơi giữa ký tự 3 byte (tiếng Việt) thì bỏ nửa ký tự, không để lại UTF-8 hỏng.
func TestParkReason_TruncatesOnRuneBoundary(t *testing.T) {
	got := parkReason("%s", strings.Repeat("ế", 300)) // 900 byte; 500 = 166*3 + 2
	if !utf8.ValidString(got) || len(got) > 500 || len(got) < 497 || strings.Contains(got, "�") {
		t.Fatalf("parkReason: valid=%v len=%d", utf8.ValidString(got), len(got))
	}
	if short := parkReason("ngắn %d", 1); short != "ngắn 1" {
		t.Fatalf("lý do ngắn bị đổi: %q", short)
	}
}

// /health không được treo khi broker half-open: quá hạn trả ok=false; trong lúc lần đọc trước còn treo, probe sau không
// dựng thêm goroutine / channel; thả ra rồi đọc lại được bình thường.
func TestDLQDepth_BoundedAndSingleFlight(t *testing.T) {
	release := make(chan struct{})
	var probes atomic.Int32
	c := &Consumer{depthTimeout: 100 * time.Millisecond}
	c.depthProbe = func() (int, bool) {
		if probes.Add(1) == 1 {
			<-release // broker treo
		}
		return 7, true
	}

	start := time.Now()
	if depth, ok := c.DLQDepth(); ok || depth != 0 || time.Since(start) > 2*time.Second {
		t.Fatalf("DLQDepth treo = %d, %v sau %v; muốn (0,false) nhanh", depth, ok, time.Since(start))
	}
	start = time.Now()
	if _, ok := c.DLQDepth(); ok || time.Since(start) > 50*time.Millisecond || probes.Load() != 1 {
		t.Fatalf("probe chồng: ok=%v sau %v, số lần đọc %d; muốn false ngay và đúng 1 lần đọc", ok, time.Since(start), probes.Load())
	}
	close(release)
	eventually2(t, func() bool { depth, ok := c.DLQDepth(); return ok && depth == 7 })
}

func eventually2(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("hết giờ chờ điều kiện")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestPublisher_CloseReleasesChannel(t *testing.T) {
	p := NewPublisher()
	conn := rabbittest.Dial(t)
	if err := p.Attach(conn); err != nil {
		t.Fatal(err)
	}
	ch := p.ch
	if ch == nil || ch.IsClosed() {
		t.Fatal("Attach phải mở channel")
	}
	p.Close()
	p.Close() // idempotent
	if p.ch != nil || !ch.IsClosed() {
		t.Fatal("Close phải đóng channel publish")
	}
}
