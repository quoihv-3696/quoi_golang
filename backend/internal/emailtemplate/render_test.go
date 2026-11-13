package emailtemplate_test

import (
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/emailtemplate"
)

const appURL = "http://localhost:3000/applications/HS-20261113-000001"

func TestNotification_RendersLinkTitleBodyAndBrand(t *testing.T) {
	html, text, err := emailtemplate.Notification(emailtemplate.NotificationData{
		FullName: "Nguyễn Văn An", Title: "Hồ sơ HS-20261113-000001 đã được duyệt",
		Body: "Dòng 1\nDòng 2", Code: "HS-20261113-000001", URL: appURL,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`href="` + appURL + `"`, "Xem hồ sơ", "Hồ sơ HS-20261113-000001 đã được duyệt",
		"Xin chào Nguyễn Văn An,", "HS-20261113-000001", "#B3262E", ">DV<", "Cổng dịch vụ công"} {
		if !strings.Contains(html, want) {
			t.Errorf("html thiếu %q", want)
		}
	}
	for _, want := range []string{"Xin chào Nguyễn Văn An,", "Hồ sơ HS-20261113-000001 đã được duyệt", "Dòng 1\nDòng 2",
		"Mã hồ sơ: HS-20261113-000001", "Xem hồ sơ: " + appURL, "Cổng dịch vụ công"} {
		if !strings.Contains(text, want) {
			t.Errorf("text thiếu %q:\n%s", want, text)
		}
	}
	if strings.Contains(html, "<link") || strings.Contains(html, "<img") || strings.Contains(html, "src=") {
		t.Error("email không được có tài nguyên ngoài")
	}
}

// Dữ liệu người dùng phải được escape trong HTML và giữ nguyên văn trong bản text.
func TestNotification_EscapesUserDataInHTMLOnly(t *testing.T) {
	const evil = `<script>alert(1)</script>`
	html, text, err := emailtemplate.Notification(emailtemplate.NotificationData{
		FullName: evil, Title: "t", Body: evil + ` "q" & co`, Code: "HS-1", URL: appURL,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "<script>") || !strings.Contains(html, "&lt;script&gt;") || !strings.Contains(html, "&amp; co") {
		t.Errorf("html chưa escape đúng: %s", html)
	}
	if !strings.Contains(text, evil) {
		t.Errorf("text phải giữ nguyên văn %q: %s", evil, text)
	}
}

func TestAccountCreated_RendersCredentialsAndEscapes(t *testing.T) {
	const loginURL = "http://localhost:3000/login"
	html, text, err := emailtemplate.AccountCreated(emailtemplate.AccountData{
		FullName: "Trần Thị B", LoginLabel: "Số CCCD", LoginName: "012345678901", Password: "Ab&<c>9", URL: loginURL,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Số CCCD", "012345678901", "Ab&amp;&lt;c&gt;9", `href="` + loginURL + `"`, "Đăng nhập", "monospace", "đổi mật khẩu"} {
		if !strings.Contains(html, want) {
			t.Errorf("html thiếu %q", want)
		}
	}
	for _, want := range []string{"Số CCCD: 012345678901", "Mật khẩu tạm: Ab&<c>9", "Đăng nhập: " + loginURL, "Xin chào Trần Thị B,"} {
		if !strings.Contains(text, want) {
			t.Errorf("text thiếu %q:\n%s", want, text)
		}
	}
}
