package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// CitizenProfileHandler là API công dân xem / tự sửa hồ sơ của chính mình.
type CitizenProfileHandler struct {
	svc *services.CitizenProfileService
}

func NewCitizenProfileHandler(svc *services.CitizenProfileService) *CitizenProfileHandler {
	return &CitizenProfileHandler{svc: svc}
}

// Get godoc
//
//	@Summary		Hồ sơ của công dân đang đăng nhập
//	@Description	Thông tin cá nhân, updated_at (gửi lại khi sửa), tổng số hồ sơ đã nộp và 5 hồ sơ nộp gần nhất (danh sách đầy đủ ở /me/applications).
//	@Tags			Citizen
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	dto.ProfileResponse
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập, token không còn hiệu lực, hoặc token cán bộ"
//	@Failure		403	{object}	apperr.Response	"Tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu trước (password_change_required)"
//	@Failure		503	{object}	apperr.Response	"Không kiểm tra được phiên đăng nhập (Redis)"
//	@Router			/me/profile [get]
func (h *CitizenProfileHandler) Get(c *echo.Context) error {
	citizen, ok := auth.CitizenFrom(c)
	if !ok {
		return apperr.Unauthorized("Chưa đăng nhập")
	}
	profile, err := h.svc.Get(c.Request().Context(), citizen)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, profileResponse(profile))
}

// Update godoc
//
//	@Summary		Công dân sửa hồ sơ của mình
//	@Description	Thay toàn bộ thông tin cá nhân (không đổi được CCCD, mật khẩu đổi ở /me/password). Bắt buộc gửi updated_at đã đọc từ GET: hồ sơ bị sửa ở nơi khác sau lúc đọc → 409 stale_update. Gửi citizen_id_number khác số đang lưu → 422 (rỗng / null / không gửi thì bỏ qua). Trả về hồ sơ như GET.
//	@Tags			Citizen
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dto.UpdateProfileRequest	true	"Thông tin cá nhân và updated_at đã đọc"
//	@Success		200		{object}	dto.ProfileResponse
//	@Failure		400		{object}	apperr.Response	"Body không phải JSON hợp lệ"
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập, token không còn hiệu lực, hoặc token cán bộ"
//	@Failure		403		{object}	apperr.Response	"Tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu trước (password_change_required)"
//	@Failure		409		{object}	apperr.Response	"Hồ sơ vừa được sửa ở nơi khác (stale_update), hoặc email / SĐT đã thuộc tài khoản khác (conflict, fields chỉ ra ô trùng)"
//	@Failure		422		{object}	apperr.Response	"Dữ liệu không hợp lệ theo từng trường (kể cả đổi CCCD, thiếu updated_at)"
//	@Failure		503		{object}	apperr.Response	"Không kiểm tra được phiên đăng nhập (Redis)"
//	@Router			/me/profile [put]
func (h *CitizenProfileHandler) Update(c *echo.Context) error {
	citizen, ok := auth.CitizenFrom(c)
	if !ok {
		return apperr.Unauthorized("Chưa đăng nhập")
	}
	var req dto.UpdateProfileRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	profile, err := h.svc.Update(c.Request().Context(), citizen, req)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, profileResponse(profile))
}

func profileResponse(p *services.Profile) dto.ProfileResponse {
	return dto.NewProfileResponse(p.Citizen, p.ApplicationsCount, p.RecentApplications)
}
