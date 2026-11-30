// Package emailtemplate dựng nội dung email (HTML + văn bản thuần) từ template nhúng sẵn trong binary.
package emailtemplate

import (
	"bytes"
	"embed"
	htmltemplate "html/template"
	"strings"
	texttemplate "text/template"
)

//go:embed templates/*.html templates/*.txt
var files embed.FS

// NotificationData là dữ liệu email thông báo hồ sơ. Title / Body lấy từ chính thông báo trong hệ thống để một nguồn chữ.
type NotificationData struct {
	FullName string
	Title    string
	Body     string
	Code     string
	URL      string // link tới hồ sơ
}

// AccountData là dữ liệu email thông tin đăng nhập của tài khoản mới tạo.
type AccountData struct {
	FullName   string
	LoginLabel string // nhãn tên đăng nhập: "Email" (cán bộ) / "Số CCCD" (công dân)
	LoginName  string
	Password   string // mật khẩu tạm, chỉ nằm trong thân email
	URL        string // link trang đăng nhập
}

type block struct {
	html *htmltemplate.Template
	text *texttemplate.Template
}

// Parse một lần lúc khởi động: template hỏng thì app không lên (template.Must), không lỗi lúc đang gửi.
var blocks = map[string]block{
	"notification":    mustParseBlock("notification"),
	"account_created": mustParseBlock("account_created"),
	"digest":          mustParseBlock("digest"),
}

func mustParseBlock(name string) block {
	return block{
		html: htmltemplate.Must(htmltemplate.ParseFS(files, "templates/layout.html", "templates/"+name+".html")),
		text: texttemplate.Must(texttemplate.ParseFS(files, "templates/layout.txt", "templates/"+name+".txt")),
	}
}

// Notification dựng email thông báo hồ sơ có nút "Xem hồ sơ". Trả (html, text).
func Notification(d NotificationData) (string, string, error) {
	return render("notification", d)
}

// AccountCreated dựng email thông tin đăng nhập tài khoản mới. Trả (html, text).
func AccountCreated(d AccountData) (string, string, error) {
	return render("account_created", d)
}

func render(name string, data any) (string, string, error) {
	b := blocks[name]
	var h, t bytes.Buffer
	// Layout là template đầu tiên được parse nên ExecuteTemplate gọi theo tên file layout.
	if err := b.html.ExecuteTemplate(&h, "layout.html", data); err != nil {
		return "", "", err
	}
	if err := b.text.ExecuteTemplate(&t, "layout.txt", data); err != nil {
		return "", "", err
	}
	return h.String(), strings.TrimSpace(t.String()), nil
}
