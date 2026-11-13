package services

import "net/url"

// appLinks dựng link trong email từ APP_BASE_URL đã kiểm lúc khởi động (không có "/" cuối). Host không bao giờ lấy
// từ header request.
type appLinks struct {
	base string
}

// application là trang chi tiết hồ sơ; chưa đăng nhập thì frontend tự đẩy về /login?next=… rồi quay lại.
func (l appLinks) application(code string) string {
	return l.base + "/applications/" + url.PathEscape(code)
}

// citizenLogin là trang đăng nhập của công dân.
func (l appLinks) citizenLogin() string { return l.base + "/login" }

// staffLogin là trang đăng nhập của cán bộ.
func (l appLinks) staffLogin() string { return l.base + "/admin/login" }
