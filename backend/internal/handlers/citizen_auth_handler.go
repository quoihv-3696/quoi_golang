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
	svc *services.CitizenAuthService
}

func NewCitizenAuthHandler(svc *services.CitizenAuthService) *CitizenAuthHandler {
	return &CitizenAuthHandler{svc: svc}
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
//	@Description	Trả token (Bearer) hạn 7 ngày. Sai CCCD hay sai mật khẩu đều báo cùng một lỗi.
//	@Tags			Citizen Auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		dto.LoginCitizenRequest	true	"Số CCCD và mật khẩu"
//	@Success		200		{object}	dto.CitizenLoginResponse
//	@Failure		401		{object}	apperr.Response	"Số CCCD hoặc mật khẩu không đúng"
//	@Failure		403		{object}	apperr.Response	"Tài khoản đã bị khóa"
//	@Failure		422		{object}	apperr.Response	"Thiếu số CCCD hoặc mật khẩu"
//	@Router			/auth/login [post]
func (h *CitizenAuthHandler) Login(c *echo.Context) error {
	var req dto.LoginCitizenRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	res, err := h.svc.Login(c.Request().Context(), req)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, dto.CitizenLoginResponse{
		Token:              res.Token,
		ExpiresAt:          res.Claims.ExpiresAt.Time,
		Citizen:            dto.NewCitizenResponse(res.Citizen),
		MustChangePassword: res.Citizen.MustChangePassword,
	})
}

// Logout godoc
//
//	@Summary		Công dân đăng xuất
//	@Description	Token hiện tại bị chặn tới khi hết hạn; dùng lại sẽ nhận 401. Tài khoản bị khóa vẫn đăng xuất được.
//	@Tags			Citizen Auth
//	@Security		BearerAuth
//	@Success		204
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		503	{object}	apperr.Response	"Không lưu được trạng thái đăng xuất (Redis)"
//	@Router			/auth/logout [post]
func (h *CitizenAuthHandler) Logout(c *echo.Context) error {
	claims, ok := auth.ClaimsFrom(c)
	if !ok {
		return apperr.Unauthorized("Chưa đăng nhập")
	}
	if err := h.svc.Logout(c.Request().Context(), claims); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// Me godoc
//
//	@Summary		Thông tin công dân đang đăng nhập
//	@Tags			Citizen
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	dto.CitizenResponse
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập, token sai / hết hạn / đã đăng xuất, hoặc token cán bộ"
//	@Failure		403	{object}	apperr.Response	"Tài khoản đã bị khóa"
//	@Failure		503	{object}	apperr.Response	"Không kiểm tra được phiên đăng nhập (Redis)"
//	@Router			/me [get]
func (h *CitizenAuthHandler) Me(c *echo.Context) error {
	actor, ok := auth.ActorFrom(c)
	if !ok {
		return apperr.Unauthorized("Chưa đăng nhập")
	}
	citizen, err := h.svc.Profile(c.Request().Context(), actor.ID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, dto.NewCitizenResponse(citizen))
}
