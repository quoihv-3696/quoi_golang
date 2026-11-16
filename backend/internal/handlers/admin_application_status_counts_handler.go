package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

// StatusCounts godoc
//
//	@Summary		Số hồ sơ theo trạng thái
//	@Description	Đếm hồ sơ của tab theo từng trạng thái bằng một truy vấn GROUP BY (thẻ số liệu ở trang tổng quan), thay cho gọi danh sách size=1 mỗi trạng thái. Phạm vi và tab như GET /admin/applications: tab=all chỉ manager / super admin; mặc định super admin all, còn lại holding. Số của mỗi trạng thái bằng meta.total của danh sách cùng tab + status; trạng thái không có hồ sơ là 0.
//	@Tags			Admin Applications
//	@Produce		json
//	@Security		BearerAuth
//	@Param			tab	query		string	false	"Tab"	Enums(holding, handled, all)
//	@Success		200	{object}	dto.ApplicationStatusCountsResponse
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		422	{object}	apperr.Response	"Tab không hợp lệ (staff không có tab all)"
//	@Router			/admin/applications/status-counts [get]
func (h *AdminApplicationHandler) StatusCounts(c *echo.Context) error {
	staff, err := currentStaff(c)
	if err != nil {
		return err
	}
	counts, err := h.svc.StatusCounts(c.Request().Context(), staff, c.QueryParam("tab"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, counts)
}
