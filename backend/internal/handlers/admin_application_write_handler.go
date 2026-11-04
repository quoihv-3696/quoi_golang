package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

// Seen godoc
//
//	@Summary		Đánh dấu đã xem hồ sơ mới
//	@Description	Chỉ người đang giữ hồ sơ mới ghi nhận (lần đầu mở); người khác trong phạm vi gọi thì không đổi gì. Ngoài phạm vi → 404.
//	@Tags			Admin Applications
//	@Security		BearerAuth
//	@Param			id	path	int	true	"ID hồ sơ"
//	@Success		204
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có hồ sơ này trong phạm vi của bạn"
//	@Router			/admin/applications/{id}/seen [post]
func (h *AdminApplicationHandler) Seen(c *echo.Context) error {
	staff, id, err := staffAndID(c)
	if err != nil {
		return err
	}
	if err := h.svc.MarkSeen(c.Request().Context(), staff, id); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// Delete godoc
//
//	@Summary		Xóa mềm hồ sơ đã trả kết quả
//	@Description	Chỉ super admin. Hồ sơ chưa trả kết quả → 409. Tài liệu, lịch sử, thông báo được giữ.
//	@Tags			Admin Applications
//	@Security		BearerAuth
//	@Param			id	path	int	true	"ID hồ sơ"
//	@Success		204
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có hồ sơ này"
//	@Failure		409	{object}	apperr.Response	"Hồ sơ chưa trả kết quả"
//	@Router			/admin/applications/{id} [delete]
func (h *AdminApplicationHandler) Delete(c *echo.Context) error {
	staff, id, err := staffAndID(c)
	if err != nil {
		return err
	}
	if err := h.svc.Delete(c.Request().Context(), staff, id); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
