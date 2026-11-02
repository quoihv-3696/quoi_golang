package handlers

import (
	"context"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
)

// Lock godoc
//
//	@Summary		Khóa tài khoản cán bộ
//	@Description	Chỉ super admin. Cán bộ bị khóa nhận 403 mã account_locked ở mọi request (kể cả đăng nhập) tới khi được mở khóa. Không tự khóa mình (422); không khóa super admin hoạt động cuối cùng (409). Không đổi updated_at. Đã khóa thì không làm gì thêm.
//	@Tags			Admin Staff Account
//	@Security		BearerAuth
//	@Param			id	path	int	true	"ID cán bộ"
//	@Success		204
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có cán bộ"
//	@Failure		409	{object}	apperr.Response	"Là super admin hoạt động cuối cùng"
//	@Failure		422	{object}	apperr.Response	"Tự khóa chính mình"
//	@Router			/admin/staff-accounts/{id}/lock [patch]
func (h *AdminStaffAccountHandler) Lock(c *echo.Context) error {
	actor, err := currentStaff(c)
	if err != nil {
		return err
	}
	return h.changeStatus(c, func(ctx context.Context, id uint) error { return h.svc.Lock(ctx, actor.ID, id) })
}

// Unlock godoc
//
//	@Summary		Mở khóa tài khoản cán bộ
//	@Description	Chỉ super admin. Mọi phiên cấp trước đó hết hiệu lực (kể cả token giữ từ trước lúc khóa): cán bộ phải đăng nhập lại. Không đổi updated_at. Đang hoạt động thì không làm gì thêm.
//	@Tags			Admin Staff Account
//	@Security		BearerAuth
//	@Param			id	path	int	true	"ID cán bộ"
//	@Success		204
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có cán bộ"
//	@Router			/admin/staff-accounts/{id}/unlock [patch]
func (h *AdminStaffAccountHandler) Unlock(c *echo.Context) error {
	return h.changeStatus(c, h.svc.Unlock)
}

func (h *AdminStaffAccountHandler) changeStatus(c *echo.Context, change func(ctx context.Context, id uint) error) error {
	id, err := pathID(c, "id", msgStaffNotFound)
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
//	@Summary		Cấp lại mật khẩu cán bộ
//	@Description	Chỉ super admin. Mật khẩu 8–72 byte do super admin nhập; cán bộ bị bắt đổi ở lần đăng nhập sau và mọi phiên cũ hết hiệu lực. Không đổi updated_at. Không tự cấp lại cho mình (422 ô id): tự đổi qua PUT /admin/me/password.
//	@Tags			Admin Staff Account
//	@Accept			json
//	@Security		BearerAuth
//	@Param			id		path	int							true	"ID cán bộ"
//	@Param			body	body	dto.ResetPasswordRequest	true	"Mật khẩu tạm"
//	@Success		204
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có cán bộ"
//	@Failure		422	{object}	apperr.Response	"Mật khẩu không hợp lệ hoặc tự cấp lại cho mình"
//	@Router			/admin/staff-accounts/{id}/password [patch]
func (h *AdminStaffAccountHandler) ResetPassword(c *echo.Context) error {
	actor, err := currentStaff(c)
	if err != nil {
		return err
	}
	id, err := pathID(c, "id", msgStaffNotFound)
	if err != nil {
		return err
	}
	var req dto.ResetPasswordRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	if err := h.svc.ResetPassword(c.Request().Context(), actor.ID, id, req); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// Delete godoc
//
//	@Summary		Xóa cán bộ
//	@Description	Chỉ super admin, xóa mềm (email dùng lại được). Không tự xóa mình (422); còn giữ hồ sơ chưa trả kết quả hoặc là super admin hoạt động cuối cùng → 409. Xóa được thì bỏ trống trưởng phòng (nếu là trưởng phòng), xóa phân công dịch vụ và bỏ phòng ban; lịch sử hồ sơ được giữ.
//	@Tags			Admin Staff Account
//	@Security		BearerAuth
//	@Param			id	path	int	true	"ID cán bộ"
//	@Success		204
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có cán bộ"
//	@Failure		409	{object}	apperr.Response	"Còn hồ sơ chưa trả kết quả, hoặc là super admin hoạt động cuối cùng"
//	@Failure		422	{object}	apperr.Response	"Tự xóa chính mình"
//	@Router			/admin/staff-accounts/{id} [delete]
func (h *AdminStaffAccountHandler) Delete(c *echo.Context) error {
	actor, err := currentStaff(c)
	if err != nil {
		return err
	}
	id, err := pathID(c, "id", msgStaffNotFound)
	if err != nil {
		return err
	}
	if err := h.svc.Delete(c.Request().Context(), actor.ID, id); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
