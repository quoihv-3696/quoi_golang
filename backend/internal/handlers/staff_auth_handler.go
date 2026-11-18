package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

type StaffAuthHandler struct {
	svc     *services.StaffAuthService
	cookies authCookies
	limits  AuthLimits
}

// NewStaffAuthHandler: cookieSecure bật cờ Secure cho cookie phiên (admin_token, admin_refresh, admin_signed_in) khi chạy
// sau HTTPS (COOKIE_SECURE); limits là các bucket rate limit theo email và theo family refresh token (trường nil = không
// giới hạn).
func NewStaffAuthHandler(svc *services.StaffAuthService, cookieSecure bool, limits AuthLimits) *StaffAuthHandler {
	return &StaffAuthHandler{svc: svc, cookies: staffCookies(cookieSecure), limits: limits}
}

// Login godoc
//
//	@Summary		Cán bộ đăng nhập bằng email
//	@Description	Trả access token (Bearer, EdDSA) trong access_token, đặt cookie admin_refresh (HttpOnly, SameSite=Strict, Path=/api/admin/auth) giữ refresh token để gọi POST /admin/auth/refresh, và cookie admin_signed_in=1 cho admin UI. Sai email hay sai mật khẩu đều báo cùng một lỗi. staff.must_change_password = true thì phải đổi mật khẩu trước khi dùng chức năng khác. Rate limit theo IP (login_ip_staff, 20 lần / phút, dồn tối đa 10) và theo email (login_id_staff, 10 lần / phút, dồn tối đa 5), tính cả lần đúng; response mang X-RateLimit-Limit / -Remaining / -Reset của bucket chặt nhất.
//	@Tags			Admin Auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		dto.LoginStaffRequest	true	"Email và mật khẩu"
//	@Success		200		{object}	dto.StaffLoginResponse
//	@Failure		401		{object}	apperr.Response	"Email hoặc mật khẩu không đúng"
//	@Failure		403		{object}	apperr.Response	"Tài khoản đã bị khóa (error.code = account_locked)"
//	@Failure		422		{object}	apperr.Response	"Thiếu email hoặc mật khẩu"
//	@Failure		429		{object}	apperr.Response	"Vượt rate limit (theo IP hoặc email), hoặc sai quá 5 lần trong 15 phút (theo email + IP); header Retry-After là số giây phải chờ"
//	@Failure		503		{object}	apperr.Response	"Không kiểm tra được rate limit / giới hạn đăng nhập (Redis)"
//	@Router			/admin/auth/login [post]
func (h *StaffAuthHandler) Login(c *echo.Context) error {
	var req dto.LoginStaffRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	if err := h.limits.Login.check(c, req.Email); err != nil {
		return err
	}
	res, err := h.svc.Login(c.Request().Context(), req, c.RealIP())
	if err != nil {
		return err
	}
	h.cookies.setSession(c, res.Session)
	return c.JSON(http.StatusOK, dto.StaffLoginResponse{
		AccessTokenResponse: newAccessTokenResponse(res.Session),
		Staff:               dto.NewStaffResponse(res.Staff),
	})
}

// Logout godoc
//
//	@Summary		Cán bộ đăng xuất
//	@Description	Luôn trả 204: thu hồi chuỗi refresh token (theo cookie admin_refresh) và chặn access token (theo Bearer) nếu hợp lệ, rồi xóa cookie phiên. Lỗi từng bước chỉ ghi log phía server. Bắt buộc header X-Requested-With: psms (thiếu → 403) và Origin (nếu có) phải thuộc APP_ALLOWED_ORIGINS.
//	@Tags			Admin Auth
//	@Param			X-Requested-With	header		string	true	"Phải là psms"
//	@Success		204
//	@Failure		403	{object}	apperr.Response	"Thiếu header X-Requested-With hoặc Origin không được phép"
//	@Router			/admin/auth/logout [post]
func (h *StaffAuthHandler) Logout(c *echo.Context) error {
	r := c.Request()
	h.svc.Logout(r.Context(), h.cookies.accessToken(r), h.cookies.refreshToken(r))
	h.cookies.clearAll(c)
	return c.NoContent(http.StatusNoContent)
}

// Me godoc
//
//	@Summary		Thông tin cán bộ đang đăng nhập
//	@Description	Gọi được cả khi chưa đổi mật khẩu bắt buộc (UI đọc must_change_password để dẫn tới trang đổi mật khẩu).
//	@Tags			Admin
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	dto.StaffResponse
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập, token sai / hết hạn / đã đăng xuất / cấp trước lần đổi mật khẩu, hoặc token công dân"
//	@Failure		403	{object}	apperr.Response	"Tài khoản đã bị khóa (error.code = account_locked)"
//	@Failure		503	{object}	apperr.Response	"Không kiểm tra được phiên đăng nhập (Redis)"
//	@Router			/admin/me [get]
func (h *StaffAuthHandler) Me(c *echo.Context) error {
	staff, ok := auth.StaffFrom(c)
	if !ok {
		return apperr.Unauthorized("Chưa đăng nhập")
	}
	return c.JSON(http.StatusOK, dto.NewStaffResponse(staff))
}

// ChangePassword godoc
//
//	@Summary		Cán bộ đổi mật khẩu
//	@Description	Bắt buộc khi must_change_password = true (tài khoản mới cấp / vừa reset). Mọi phiên cũ (access và refresh token, mọi thiết bị) bị thu hồi; trả access token mới, cookie admin_refresh được thay bằng refresh token của phiên mới.
//	@Tags			Admin
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dto.ChangePasswordRequest	true	"Mật khẩu hiện tại và mật khẩu mới"
//	@Success		200		{object}	dto.AccessTokenResponse
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập, token không còn hiệu lực, hoặc mật khẩu vừa được đổi ở phiên khác"
//	@Failure		403		{object}	apperr.Response	"Tài khoản đã bị khóa (error.code = account_locked)"
//	@Failure		422		{object}	apperr.Response	"Mật khẩu hiện tại sai, mật khẩu mới không hợp lệ hoặc trùng mật khẩu cũ"
//	@Failure		429		{object}	apperr.Response	"Sai mật khẩu hiện tại quá 5 lần trong 15 phút (theo tài khoản); header Retry-After là số giây phải chờ"
//	@Failure		503		{object}	apperr.Response	"Không kiểm tra được giới hạn thử mật khẩu (Redis)"
//	@Router			/admin/me/password [put]
func (h *StaffAuthHandler) ChangePassword(c *echo.Context) error {
	staff, ok := auth.StaffFrom(c)
	if !ok {
		return apperr.Unauthorized("Chưa đăng nhập")
	}
	var req dto.ChangePasswordRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	res, err := h.svc.ChangePassword(c.Request().Context(), staff, req)
	if err != nil {
		return err
	}
	h.cookies.setSession(c, res)
	return c.JSON(http.StatusOK, newAccessTokenResponse(res))
}
