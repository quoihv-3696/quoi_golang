package handlers

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// authCookies là các cookie phiên của một nhóm người dùng (công dân hoặc cán bộ):
//   - legacy (admin_token / citizen_token, Path=/): cookie access token của frontend cũ. Chỉ còn trong bước expand của
//     refresh token; phase 01b gỡ khi frontend chuyển sang Bearer.
//   - refresh (citizen_refresh / admin_refresh): HttpOnly, SameSite=Strict, Path hẹp (/api/auth hoặc /api/admin/auth)
//     nên trình duyệt chỉ gửi nó tới /refresh và /logout của đúng nhóm.
//   - marker (admin_signed_in=1, chỉ cán bộ, Path=/): cho proxy.ts của frontend chặn sớm trang admin khi chưa đăng nhập.
//     Không phải bí mật (không cho quyền gì), SameSite=Lax để bấm link từ nơi khác vào vẫn thấy mình đã đăng nhập.
//
// Secure bật khi chạy sau HTTPS (COOKIE_SECURE).
type authCookies struct {
	legacyName  string
	refreshName string
	refreshPath string
	marker      bool
	secure      bool
}

func citizenCookies(secure bool) authCookies {
	return authCookies{legacyName: auth.CitizenCookie, refreshName: auth.CitizenRefreshCookie, refreshPath: "/api/auth", secure: secure}
}

func staffCookies(secure bool) authCookies {
	return authCookies{legacyName: auth.AdminCookie, refreshName: auth.AdminRefreshCookie, refreshPath: "/api/admin/auth",
		marker: true, secure: secure}
}

// setSession đặt cookie cho phiên vừa cấp (đăng nhập, đổi mật khẩu): cookie cũ giữ access token, refresh token, marker.
func (a authCookies) setSession(c *echo.Context, s *services.Session) {
	c.SetCookie(a.cookie(a.legacyName, s.Token, "/", s.Claims.ExpiresAt.Time, http.SameSiteStrictMode))
	a.setRefresh(c, s)
}

// setRefresh đặt refresh token và marker (xoay token ở /refresh chỉ đổi hai cookie này).
func (a authCookies) setRefresh(c *echo.Context, s *services.Session) {
	c.SetCookie(a.cookie(a.refreshName, s.RefreshToken, a.refreshPath, s.RefreshExpiresAt, http.SameSiteStrictMode))
	if a.marker {
		c.SetCookie(a.cookie(auth.AdminMarkerCookie, "1", "/", s.RefreshExpiresAt, http.SameSiteLaxMode))
	}
}

// clearAll xóa mọi cookie phiên (đăng xuất, hoặc refresh bị từ chối): phải khớp Path lúc đặt thì trình duyệt mới xóa.
func (a authCookies) clearAll(c *echo.Context) {
	gone := time.Unix(0, 0)
	c.SetCookie(a.expired(a.legacyName, "/", gone, http.SameSiteStrictMode))
	c.SetCookie(a.expired(a.refreshName, a.refreshPath, gone, http.SameSiteStrictMode))
	if a.marker {
		c.SetCookie(a.expired(auth.AdminMarkerCookie, "/", gone, http.SameSiteLaxMode))
	}
}

func (a authCookies) cookie(name, value, path string, expiresAt time.Time, sameSite http.SameSite) *http.Cookie {
	return &http.Cookie{Name: name, Value: value, Path: path, Expires: expiresAt, MaxAge: int(time.Until(expiresAt).Seconds()),
		HttpOnly: true, Secure: a.secure, SameSite: sameSite}
}

func (a authCookies) expired(name, path string, at time.Time, sameSite http.SameSite) *http.Cookie {
	return &http.Cookie{Name: name, Value: "", Path: path, Expires: at, MaxAge: -1, HttpOnly: true, Secure: a.secure, SameSite: sameSite}
}

// refreshToken đọc refresh token thô từ cookie; rỗng nếu không có.
func (a authCookies) refreshToken(r *http.Request) string {
	if cookie, err := r.Cookie(a.refreshName); err == nil {
		return cookie.Value
	}
	return ""
}

// accessToken đọc access token của request để đăng xuất: header Bearer, không có thì cookie cũ. Không kiểm gì ở đây:
// service tự kiểm chữ ký, và đăng xuất không bao giờ thất bại vì token hỏng.
func (a authCookies) accessToken(r *http.Request) string {
	if scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " "); ok && strings.EqualFold(scheme, "Bearer") {
		if token = strings.TrimSpace(token); token != "" {
			return token
		}
	}
	if cookie, err := r.Cookie(a.legacyName); err == nil {
		return cookie.Value
	}
	return ""
}

// refreshRejected cho biết lỗi của /refresh có nghĩa là phiên đã chết (401 hết hạn / bị thu hồi, 403 tài khoản khóa):
// cookie phải bị xóa. Lỗi hạ tầng (503, 500) và 409 refresh_superseded (tab khác vừa xoay token, cookie lúc này đã là
// token mới của tab đó) thì giữ cookie để client thử lại.
func refreshRejected(err error) bool {
	var appErr *apperr.Error
	return errors.As(err, &appErr) && (appErr.Status == http.StatusUnauthorized || appErr.Status == http.StatusForbidden)
}

// newAccessTokenResponse dựng phần access token của response từ phiên vừa cấp.
func newAccessTokenResponse(s *services.Session) dto.AccessTokenResponse {
	return dto.NewAccessTokenResponse(s.Token, s.Claims.IssuedAt.Time, s.Claims.ExpiresAt.Time)
}
