package handlers

import (
	"context"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
)

// Lock godoc
//
//	@Summary		Khóa tài khoản công dân
//	@Description	Chỉ super admin. Công dân bị khóa nhận 403 mã account_locked ở mọi request (kể cả đăng nhập) tới khi được mở khóa. Không đổi updated_at (form sửa đang mở vẫn lưu được). Đã khóa thì không làm gì thêm.
//	@Tags			Admin Citizen
//	@Security		BearerAuth
//	@Param			id	path	int	true	"ID công dân"
//	@Success		204
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có công dân"
//	@Router			/admin/citizens/{id}/lock [patch]
func (h *AdminCitizenHandler) Lock(c *echo.Context) error {
	return h.changeStatus(c, h.svc.Lock)
}

// Unlock godoc
//
//	@Summary		Mở khóa tài khoản công dân
//	@Description	Chỉ super admin. Mọi phiên cấp trước đó hết hiệu lực (kể cả token giữ từ trước lúc khóa): công dân phải đăng nhập lại. Không đổi updated_at. Đang hoạt động thì không làm gì thêm.
//	@Tags			Admin Citizen
//	@Security		BearerAuth
//	@Param			id	path	int	true	"ID công dân"
//	@Success		204
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có công dân"
//	@Router			/admin/citizens/{id}/unlock [patch]
func (h *AdminCitizenHandler) Unlock(c *echo.Context) error {
	return h.changeStatus(c, h.svc.Unlock)
}

func (h *AdminCitizenHandler) changeStatus(c *echo.Context, change func(ctx context.Context, id uint) error) error {
	id, err := pathID(c, "id", msgCitizenNotFound)
	if err != nil {
		return err
	}
	if err := change(c.Request().Context(), id); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// ResetPassword godoc
//
//	@Summary		Cấp lại mật khẩu công dân
//	@Description	Chỉ super admin. Mật khẩu 8–72 byte do super admin nhập; công dân bị bắt đổi ở lần đăng nhập sau và mọi phiên cũ hết hiệu lực. Không đổi updated_at.
//	@Tags			Admin Citizen
//	@Accept			json
//	@Security		BearerAuth
//	@Param			id		path	int							true	"ID công dân"
//	@Param			body	body	dto.ResetPasswordRequest	true	"Mật khẩu tạm"
//	@Success		204
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có công dân"
//	@Failure		422	{object}	apperr.Response	"Mật khẩu không hợp lệ"
//	@Router			/admin/citizens/{id}/password [patch]
func (h *AdminCitizenHandler) ResetPassword(c *echo.Context) error {
	id, err := pathID(c, "id", msgCitizenNotFound)
	if err != nil {
		return err
	}
	var req dto.ResetPasswordRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	if err := h.svc.ResetPassword(c.Request().Context(), id, req); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// Delete godoc
//
//	@Summary		Xóa công dân
//	@Description	Chỉ super admin, xóa mềm (CCCD / email / SĐT dùng lại được). Còn hồ sơ chưa trả kết quả → 409. Hồ sơ đã đóng và thông báo được giữ lại.
//	@Tags			Admin Citizen
//	@Security		BearerAuth
//	@Param			id	path	int	true	"ID công dân"
//	@Success		204
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có công dân"
//	@Failure		409	{object}	apperr.Response	"Còn hồ sơ chưa trả kết quả"
//	@Router			/admin/citizens/{id} [delete]
func (h *AdminCitizenHandler) Delete(c *echo.Context) error {
	id, err := pathID(c, "id", msgCitizenNotFound)
	if err != nil {
		return err
	}
	if err := h.svc.Delete(c.Request().Context(), id); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
