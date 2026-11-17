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
}

// NewCitizenAuthHandler: cookieSecure bật cờ Secure cho cookie phiên (citizen_token, citizen_refresh) khi chạy sau HTTPS
// (COOKIE_SECURE).
func NewCitizenAuthHandler(svc *services.CitizenAuthService, cookieSecure bool) *CitizenAuthHandler {
	return &CitizenAuthHandler{svc: svc, cookies: citizenCookies(cookieSecure)}
}

// Register godoc
//
//	@Summary		Công dân đăng ký tài khoản
//	@Description	Tên đăng nhập là số CCCD 12 chữ số (không nhận CMND 9 số). Mật khẩu 8–72 byte.
//	@Tags			Citizen Auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		dto.RegisterCitizenRequest	true	"Thông tin đăng ký"
//	@Success		201		{object}	dto.CitizenResponse
//	@Failure		400		{object}	apperr.Response	"Body không phải JSON hợp lệ"
//	@Failure		409		{object}	apperr.Response	"CCCD, email hoặc số điện thoại đã thuộc tài khoản khác (fields chỉ ra trường trùng)"
//	@Failure		422		{object}	apperr.Response	"Dữ liệu không hợp lệ (fields theo từng trường)"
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
//	@Description	Trả access token (Bearer, EdDSA) trong access_token và đặt cookie citizen_refresh (HttpOnly, SameSite=Strict, Path=/api/auth) giữ refresh token để gọi POST /auth/refresh. Trường token và cookie citizen_token là đường cũ, trùng access_token, sẽ bỏ khi frontend chuyển sang Bearer. Sai CCCD hay sai mật khẩu đều báo cùng một lỗi.
//	@Tags			Citizen Auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		dto.LoginCitizenRequest	true	"Số CCCD và mật khẩu"
//	@Success		200		{object}	dto.CitizenLoginResponse
//	@Failure		401		{object}	apperr.Response	"Số CCCD hoặc mật khẩu không đúng"
//	@Failure		403		{object}	apperr.Response	"Tài khoản đã bị khóa (error.code = account_locked)"
//	@Failure		422		{object}	apperr.Response	"Thiếu số CCCD hoặc mật khẩu"
//	@Failure		429		{object}	apperr.Response	"Sai quá 5 lần trong 15 phút (theo số CCCD + IP); header Retry-After là số giây phải chờ"
//	@Failure		503		{object}	apperr.Response	"Không kiểm tra được giới hạn đăng nhập (Redis)"
//	@Router			/auth/login [post]
func (h *CitizenAuthHandler) Login(c *echo.Context) error {
	var req dto.LoginCitizenRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	res, err := h.svc.Login(c.Request().Context(), req, c.RealIP())
	if err != nil {
		return err
	}
	h.cookies.setSession(c, res.Session)
	return c.JSON(http.StatusOK, dto.CitizenLoginResponse{
		AccessTokenResponse: newAccessTokenResponse(res.Session),
		Token:               res.Token,
		Citizen:             dto.NewCitizenResponse(res.Citizen),
	})
}

// Logout godoc
//
//	@Summary		Công dân đăng xuất
//	@Description	Luôn trả 204: thu hồi chuỗi refresh token (theo cookie citizen_refresh) và chặn access token (theo Bearer hoặc cookie citizen_token cũ) nếu hợp lệ, rồi xóa cookie phiên. Lỗi từng bước chỉ ghi log phía server. Origin (nếu có) phải thuộc APP_ALLOWED_ORIGINS.
//	@Tags			Citizen Auth
//	@Success		204
//	@Failure		403	{object}	apperr.Response	"Origin không được phép"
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
//	@Success		200		{object}	dto.TokenResponse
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
	return c.JSON(http.StatusOK, dto.TokenResponse{AccessTokenResponse: newAccessTokenResponse(res), Token: res.Token})
}
