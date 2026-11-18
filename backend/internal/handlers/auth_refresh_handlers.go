package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

// Refresh godoc
//
//	@Summary		Công dân đổi refresh token lấy access token mới
//	@Description	Đọc refresh token từ cookie citizen_refresh (không có body), xoay vòng: trả access token mới và cookie refresh mới; token cũ dùng một lần. Trình lại token vừa bị request khác xoay trong 10 giây (vd. hai tab cùng refresh) → 409 refresh_superseded, giữ cookie, thử lại. Quá 10 giây là reuse: thu hồi cả chuỗi phiên và ghi nhật ký auth.token_reuse. Origin (nếu có) phải thuộc APP_ALLOWED_ORIGINS và header X-Requested-With: psms bắt buộc (chống CSRF). Thiếu / sai / hết hạn / đã thu hồi → 401 và xóa cookie. Rate limit theo phiên đăng nhập (số lần xoay của cả family refresh token: 10 lần / phút, dồn tối đa 5) và theo IP (300 lần / phút, dồn tối đa 100); bị 429 thì token không bị xoay, cookie giữ nguyên. Redis lỗi thì bỏ qua rate limit (không đăng xuất người dùng).
//	@Tags			Citizen Auth
//	@Produce		json
//	@Param			X-Requested-With	header		string	true	"Phải là psms"
//	@Success		200					{object}	dto.AccessTokenResponse
//	@Failure		401					{object}	apperr.Response	"Refresh token thiếu, sai, hết hạn, quá tuổi tối đa, đã thu hồi / đã dùng, hoặc mật khẩu đã đổi, tài khoản đã xóa"
//	@Failure		403					{object}	apperr.Response	"Origin không được phép, thiếu header X-Requested-With, hoặc tài khoản bị khóa (error.code = account_locked)"
//	@Failure		409					{object}	apperr.Response	"Token vừa được request khác xoay trong 10 giây (error.code = refresh_superseded): phiên còn, cookie giữ nguyên, thử lại"
//	@Failure		429					{object}	apperr.Response	"Vượt rate limit theo phiên đăng nhập hoặc theo IP; header Retry-After là số giây phải chờ, phiên và cookie vẫn còn"
//	@Failure		503					{object}	apperr.Response	"Lỗi hạ tầng tạm thời"
//	@Router			/auth/refresh [post]
func (h *CitizenAuthHandler) Refresh(c *echo.Context) error {
	sess, err := h.svc.Refresh(c.Request().Context(), h.cookies.refreshToken(c.Request()), h.limits.RefreshFamily.gate(c))
	if err != nil {
		if refreshRejected(err) {
			h.cookies.clearAll(c)
		}
		return err
	}
	h.cookies.setRefresh(c, sess)
	return c.JSON(http.StatusOK, newAccessTokenResponse(sess))
}

// Refresh godoc
//
//	@Summary		Cán bộ đổi refresh token lấy access token mới
//	@Description	Đọc refresh token từ cookie admin_refresh (không có body), xoay vòng: trả access token mới và cookie refresh mới; token cũ dùng một lần. Trình lại token vừa bị request khác xoay trong 10 giây (vd. hai tab cùng refresh) → 409 refresh_superseded, giữ cookie, thử lại. Quá 10 giây là reuse: thu hồi cả chuỗi phiên và ghi nhật ký auth.token_reuse. Origin (nếu có) phải thuộc APP_ALLOWED_ORIGINS và header X-Requested-With: psms bắt buộc (chống CSRF). Thiếu / sai / hết hạn / đã thu hồi → 401 và xóa cookie. Rate limit theo phiên đăng nhập (số lần xoay của cả family refresh token: 10 lần / phút, dồn tối đa 5) và theo IP (300 lần / phút, dồn tối đa 100); bị 429 thì token không bị xoay, cookie giữ nguyên. Redis lỗi thì bỏ qua rate limit (không đăng xuất người dùng).
//	@Tags			Admin Auth
//	@Produce		json
//	@Param			X-Requested-With	header		string	true	"Phải là psms"
//	@Success		200					{object}	dto.AccessTokenResponse
//	@Failure		401					{object}	apperr.Response	"Refresh token thiếu, sai, hết hạn, quá tuổi tối đa, đã thu hồi / đã dùng, hoặc mật khẩu đã đổi, tài khoản đã xóa"
//	@Failure		403					{object}	apperr.Response	"Origin không được phép, thiếu header X-Requested-With, hoặc tài khoản bị khóa (error.code = account_locked)"
//	@Failure		409					{object}	apperr.Response	"Token vừa được request khác xoay trong 10 giây (error.code = refresh_superseded): phiên còn, cookie giữ nguyên, thử lại"
//	@Failure		429					{object}	apperr.Response	"Vượt rate limit theo phiên đăng nhập hoặc theo IP; header Retry-After là số giây phải chờ, phiên và cookie vẫn còn"
//	@Failure		503					{object}	apperr.Response	"Lỗi hạ tầng tạm thời"
//	@Router			/admin/auth/refresh [post]
func (h *StaffAuthHandler) Refresh(c *echo.Context) error {
	sess, err := h.svc.Refresh(c.Request().Context(), h.cookies.refreshToken(c.Request()), h.limits.RefreshFamily.gate(c))
	if err != nil {
		if refreshRejected(err) {
			h.cookies.clearAll(c)
		}
		return err
	}
	h.cookies.setRefresh(c, sess)
	return c.JSON(http.StatusOK, newAccessTokenResponse(sess))
}
