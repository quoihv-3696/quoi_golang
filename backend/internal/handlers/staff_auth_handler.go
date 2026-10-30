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
	svc    *services.StaffAuthService
	cookie sessionCookie
}

// NewStaffAuthHandler: cookieSecure bật cờ Secure cho cookie admin_token khi chạy sau HTTPS (COOKIE_SECURE).
func NewStaffAuthHandler(svc *services.StaffAuthService, cookieSecure bool) *StaffAuthHandler {
	return &StaffAuthHandler{svc: svc, cookie: sessionCookie{name: auth.AdminCookie, secure: cookieSecure}}
}

// Login godoc
//
//	@Summary		Cán bộ đăng nhập bằng email
//	@Description	Set cookie admin_token (HttpOnly, SameSite=Strict) cho admin UI và trả token (Bearer) cho Swagger, hạn 7 ngày. Sai email hay sai mật khẩu đều báo cùng một lỗi. staff.must_change_password = true thì phải đổi mật khẩu trước khi dùng chức năng khác.
//	@Tags			Admin Auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		dto.LoginStaffRequest	true	"Email và mật khẩu"
//	@Success		200		{object}	dto.StaffLoginResponse
//	@Failure		401		{object}	apperr.Response	"Email hoặc mật khẩu không đúng"
//	@Failure		403		{object}	apperr.Response	"Tài khoản đã bị khóa (error.code = account_locked)"
//	@Failure		422		{object}	apperr.Response	"Thiếu email hoặc mật khẩu"
//	@Failure		429		{object}	apperr.Response	"Sai quá 5 lần trong 15 phút (theo email + IP); header Retry-After là số giây phải chờ"
//	@Failure		503		{object}	apperr.Response	"Không kiểm tra được giới hạn đăng nhập (Redis)"
//	@Router			/admin/auth/login [post]
func (h *StaffAuthHandler) Login(c *echo.Context) error {
	var req dto.LoginStaffRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	res, err := h.svc.Login(c.Request().Context(), req, c.RealIP())
	if err != nil {
		return err
	}
	h.cookie.set(c, res.Token, res.Claims.ExpiresAt.Time)
	return c.JSON(http.StatusOK, dto.StaffLoginResponse{
		Token:     res.Token,
		ExpiresAt: res.Claims.ExpiresAt.Time,
		Staff:     dto.NewStaffResponse(res.Staff),
	})
}

// Logout godoc
//
//	@Summary		Cán bộ đăng xuất
//	@Description	Token hiện tại bị chặn tới khi hết hạn và cookie admin_token bị xóa. Tài khoản bị khóa vẫn đăng xuất được.
//	@Tags			Admin Auth
//	@Security		BearerAuth
//	@Success		204
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		503	{object}	apperr.Response	"Không lưu được trạng thái đăng xuất (Redis)"
//	@Router			/admin/auth/logout [post]
func (h *StaffAuthHandler) Logout(c *echo.Context) error {
	claims, ok := auth.ClaimsFrom(c)
	if !ok {
		return apperr.Unauthorized("Chưa đăng nhập")
	}
	if err := h.svc.Logout(c.Request().Context(), claims); err != nil {
		return err
	}
	h.cookie.clear(c)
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
//	@Description	Bắt buộc khi must_change_password = true (tài khoản mới cấp / vừa reset). Mọi token cũ, kể cả token đang dùng, bị thu hồi; cookie admin_token được thay bằng token mới.
//	@Tags			Admin
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dto.ChangePasswordRequest	true	"Mật khẩu hiện tại và mật khẩu mới"
//	@Success		200		{object}	dto.TokenResponse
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
	h.cookie.set(c, res.Token, res.Claims.ExpiresAt.Time)
	return c.JSON(http.StatusOK, dto.TokenResponse{Token: res.Token, ExpiresAt: res.Claims.ExpiresAt.Time})
}

// ClearCookieOnUnauthorized đặt trước staffSession ở route đăng xuất: xóa cả cookie đã chết (401).
func (h *StaffAuthHandler) ClearCookieOnUnauthorized(next echo.HandlerFunc) echo.HandlerFunc {
	return h.cookie.clearOnUnauthorized(next)
}
