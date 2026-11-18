package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

type CitizenAuthHandler struct {
	svc     *services.CitizenAuthService
	cookies authCookies
	limits  AuthLimits
}

// NewCitizenAuthHandler: cookieSecure bật cờ Secure cho cookie phiên (citizen_token, citizen_refresh) khi chạy sau HTTPS
// (COOKIE_SECURE); limits là các bucket rate limit theo số CCCD và theo family refresh token (trường nil = không
// giới hạn).
func NewCitizenAuthHandler(svc *services.CitizenAuthService, cookieSecure bool, limits AuthLimits) *CitizenAuthHandler {
	return &CitizenAuthHandler{svc: svc, cookies: citizenCookies(cookieSecure), limits: limits}
}

// Register godoc
//
//	@Summary		Công dân đăng ký tài khoản
//	@Description	Tên đăng nhập là số CCCD 12 chữ số (không nhận CMND 9 số). Mật khẩu 8–72 byte. Rate limit theo IP (bucket register_ip, 10 lần / giờ, dồn tối đa 3); response mang X-RateLimit-Limit / -Remaining / -Reset.
//	@Tags			Citizen Auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		dto.RegisterCitizenRequest	true	"Thông tin đăng ký"
//	@Success		201		{object}	dto.CitizenResponse
//	@Failure		400		{object}	apperr.Response	"Body không phải JSON hợp lệ"
//	@Failure		409		{object}	apperr.Response	"CCCD, email hoặc số điện thoại đã thuộc tài khoản khác (fields chỉ ra trường trùng)"
//	@Failure		422		{object}	apperr.Response	"Dữ liệu không hợp lệ (fields theo từng trường)"
//	@Failure		429		{object}	apperr.Response	"Vượt rate limit đăng ký theo IP; header Retry-After là số giây phải chờ"
//	@Failure		503		{object}	apperr.Response	"Không kiểm tra được rate limit (Redis)"
//	@Router			/auth/register [post]
func (h *CitizenAuthHandler) Register(c *echo.Context) error {
	var req dto.RegisterCitizenRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	citizen, err := h.svc.Register(c.Request().Context(), req)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, dto.NewCitizenResponse(citizen))
}

// Login godoc
//
//	@Summary		Công dân đăng nhập bằng số CCCD
//	@Description	Trả access token (Bearer, EdDSA) trong access_token và đặt cookie citizen_refresh (HttpOnly, SameSite=Strict, Path=/api/auth) giữ refresh token để gọi POST /auth/refresh. Sai CCCD hay sai mật khẩu đều báo cùng một lỗi. Rate limit theo IP (login_ip_citizen, 20 lần / phút, dồn tối đa 10) và theo số CCCD (login_id_citizen, 10 lần / phút, dồn tối đa 5), tính cả lần đúng; response mang X-RateLimit-Limit / -Remaining / -Reset của bucket chặt nhất.
//	@Tags			Citizen Auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		dto.LoginCitizenRequest	true	"Số CCCD và mật khẩu"
//	@Success		200		{object}	dto.CitizenLoginResponse
//	@Failure		401		{object}	apperr.Response	"Số CCCD hoặc mật khẩu không đúng"
//	@Failure		403		{object}	apperr.Response	"Tài khoản đã bị khóa (error.code = account_locked)"
//	@Failure		422		{object}	apperr.Response	"Thiếu số CCCD hoặc mật khẩu"
//	@Failure		429		{object}	apperr.Response	"Vượt rate limit (theo IP hoặc số CCCD), hoặc sai quá 5 lần trong 15 phút (theo số CCCD + IP); header Retry-After là số giây phải chờ"
//	@Failure		503		{object}	apperr.Response	"Không kiểm tra được rate limit / giới hạn đăng nhập (Redis)"
//	@Router			/auth/login [post]
func (h *CitizenAuthHandler) Login(c *echo.Context) error {
	var req dto.LoginCitizenRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	if err := h.limits.Login.check(c, req.CitizenIDNumber); err != nil {
		return err
	}
	res, err := h.svc.Login(c.Request().Context(), req, c.RealIP())
	if err != nil {
		return err
	}
	h.cookies.setSession(c, res.Session)
	return c.JSON(http.StatusOK, dto.CitizenLoginResponse{
		AccessTokenResponse: newAccessTokenResponse(res.Session),
		Citizen:             dto.NewCitizenResponse(res.Citizen),
	})
}

// Logout godoc
//
//	@Summary		Công dân đăng xuất
//	@Description	Luôn trả 204: thu hồi chuỗi refresh token (theo cookie citizen_refresh) và chặn access token (theo Bearer) nếu hợp lệ, rồi xóa cookie phiên. Lỗi từng bước chỉ ghi log phía server. Bắt buộc header X-Requested-With: psms (thiếu → 403) và Origin (nếu có) phải thuộc APP_ALLOWED_ORIGINS.
//	@Tags			Citizen Auth
//	@Param			X-Requested-With	header		string	true	"Phải là psms"
//	@Success		204
//	@Failure		403	{object}	apperr.Response	"Thiếu header X-Requested-With hoặc Origin không được phép"
//	@Router			/auth/logout [post]
func (h *CitizenAuthHandler) Logout(c *echo.Context) error {
	r := c.Request()
	h.svc.Logout(r.Context(), h.cookies.accessToken(r), h.cookies.refreshToken(r))
	h.cookies.clearAll(c)
	return c.NoContent(http.StatusNoContent)
}

// Me godoc
//
//	@Summary		Thông tin công dân đang đăng nhập
//	@Tags			Citizen
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	dto.CitizenResponse
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập, token sai / hết hạn / đã đăng xuất / cấp trước lần đổi mật khẩu, hoặc token cán bộ"
//	@Failure		403	{object}	apperr.Response	"Tài khoản đã bị khóa (error.code = account_locked)"
//	@Failure		503	{object}	apperr.Response	"Không kiểm tra được phiên đăng nhập (Redis)"
//	@Router			/me [get]
func (h *CitizenAuthHandler) Me(c *echo.Context) error {
	citizen, ok := auth.CitizenFrom(c)
	if !ok {
		return apperr.Unauthorized("Chưa đăng nhập")
	}
	return c.JSON(http.StatusOK, dto.NewCitizenResponse(citizen))
}

// ChangePassword godoc
//
//	@Summary		Công dân đổi mật khẩu
//	@Description	Bắt buộc với tài khoản must_change_password (do cán bộ tạo hộ / import). Mọi phiên cũ (access và refresh token, mọi thiết bị) bị thu hồi; trả access token mới, cookie citizen_refresh được thay bằng refresh token của phiên mới.
//	@Tags			Citizen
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
//	@Router			/me/password [put]
func (h *CitizenAuthHandler) ChangePassword(c *echo.Context) error {
	citizen, ok := auth.CitizenFrom(c)
	if !ok {
		return apperr.Unauthorized("Chưa đăng nhập")
	}
	var req dto.ChangePasswordRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	res, err := h.svc.ChangePassword(c.Request().Context(), citizen, req)
	if err != nil {
		return err
	}
	h.cookies.setSession(c, res)
	return c.JSON(http.StatusOK, newAccessTokenResponse(res))
}
