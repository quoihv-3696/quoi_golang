package emailtemplate_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/events/emailtemplate"
)

func digestData(n int) emailtemplate.DigestData {
	d := emailtemplate.DigestData{
		FullName: "Trần Quản Lý", DepartmentName: "Phòng Tư pháp", RunDate: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC),
		StaleDays: 3, Total: n, ListURL: "http://localhost:3000/admin/applications?stale=1",
	}
	for i := 1; i <= n; i++ {
		d.Items = append(d.Items, emailtemplate.DigestItemData{
			Code: fmt.Sprintf("HS-%03d", i), URL: fmt.Sprintf("http://localhost:3000/admin/applications/%d", i),
			ServiceName: fmt.Sprintf("Dịch vụ %d", i), StatusName: "Đang xử lý", AssigneeName: fmt.Sprintf("Cán bộ %d", i),
			// 23:30 UTC ngày 26/11 = 06:30 ngày 27/11 giờ Việt Nam.
			LastActivityAt: time.Date(2026, 11, 26, 23, 30, 0, 0, time.UTC), DaysStale: 3 + i,
		})
	}
	return d
}

func TestDigest_RendersEveryRowAndFooter(t *testing.T) {
	html, text, err := emailtemplate.Digest(digestData(3))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Xin chào Trần Quản Lý,", "Có <strong>3</strong> hồ sơ tồn đọng quá <strong>3</strong> ngày",
		"Phòng Tư pháp", "30/11/2026", "27/11/2026 06:30", "Xem danh sách hồ sơ", `href="http://localhost:3000/admin/applications?stale=1"`} {
		if !strings.Contains(html, want) {
			t.Errorf("html thiếu %q", want)
		}
	}
	for i := 1; i <= 3; i++ {
		for _, want := range []string{fmt.Sprintf(`href="http://localhost:3000/admin/applications/%d"`, i), fmt.Sprintf(">HS-%03d<", i),
			fmt.Sprintf("Dịch vụ %d", i), fmt.Sprintf("Cán bộ %d", i), fmt.Sprintf("%d ngày", 3+i)} {
			if !strings.Contains(html, want) {
				t.Errorf("html thiếu %q", want)
			}
		}
	}
	if strings.Contains(html, "hồ sơ khác") {
		t.Error("total == len(items) thì không được có dòng 'hồ sơ khác'")
	}
	if strings.Contains(html, "<link") || strings.Contains(html, "<img") {
		t.Error("email không được có tài nguyên ngoài")
	}
	for _, want := range []string{"Có 3 hồ sơ tồn đọng quá 3 ngày tại Phòng Tư pháp tính đến ngày 30/11/2026.",
		"- HS-001 | Dịch vụ 1 | Đang xử lý | Cán bộ 1 | 27/11/2026 06:30 | 4 ngày", "http://localhost:3000/admin/applications/2",
		"Xem danh sách hồ sơ: http://localhost:3000/admin/applications?stale=1"} {
		if !strings.Contains(text, want) {
			t.Errorf("text thiếu %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "<") {
		t.Errorf("text không được chứa thẻ HTML:\n%s", text)
	}
}

func TestDigest_ShowsRemainderAndUnassigned(t *testing.T) {
	d := digestData(2)
	d.Total = 57
	d.Items[0].AssigneeName = ""
	html, text, err := emailtemplate.Digest(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{html, text} {
		if !strings.Contains(body, "và 55 hồ sơ khác") || !strings.Contains(body, "Chưa giao") || !strings.Contains(body, "57") {
			t.Errorf("thiếu 'và 55 hồ sơ khác' / 'Chưa giao' / tổng 57:\n%s", body)
		}
	}
}

func TestDigest_EscapesUserDataInHTMLOnly(t *testing.T) {
	const evil = `<script>alert(1)</script>`
	d := digestData(1)
	d.FullName, d.DepartmentName = evil, evil
	d.Items[0].ServiceName, d.Items[0].AssigneeName, d.Items[0].Code = evil, evil, evil
	html, text, err := emailtemplate.Digest(d)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "<script>") || !strings.Contains(html, "&lt;script&gt;") {
		t.Errorf("html chưa escape:\n%s", html)
	}
	if !strings.Contains(text, evil) {
		t.Errorf("text phải giữ nguyên văn:\n%s", text)
	}
}
