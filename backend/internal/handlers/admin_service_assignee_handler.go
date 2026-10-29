package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

type AdminServiceAssigneeHandler struct {
	svc *services.ServiceAssignmentService
}

func NewAdminServiceAssigneeHandler(svc *services.ServiceAssignmentService) *AdminServiceAssigneeHandler {
	return &AdminServiceAssigneeHandler{svc: svc}
}

// List godoc
//
//	@Summary		Cán bộ phụ trách dịch vụ
//	@Description	Hồ sơ mới của dịch vụ sẽ được giao cho những người này (phase 12). Manager chỉ xem dịch vụ phòng mình.
//	@Tags			Admin Service Type
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		int	true	"ID dịch vụ"
//	@Success		200	{object}	dto.ServiceAssigneeListResponse
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Cán bộ (staff), tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có dịch vụ (hoặc không thuộc phòng của manager)"
//	@Router			/admin/service-types/{id}/assignees [get]
func (h *AdminServiceAssigneeHandler) List(c *echo.Context) error {
	viewer, err := currentStaff(c)
	if err != nil {
		return err
	}
	id, err := pathID(c, "id", msgServiceNotFound)
	if err != nil {
		return err
	}
	rows, err := h.svc.List(c.Request().Context(), viewer, id)
	if err != nil {
		return err
	}
	items := make([]dto.ServiceAssigneeResponse, len(rows))
	for i, row := range rows {
		items[i] = dto.NewServiceAssigneeResponse(row)
	}
	return c.JSON(http.StatusOK, dto.ServiceAssigneeListResponse{Data: items})
}

// Add godoc
//
//	@Summary		Gán cán bộ phụ trách dịch vụ
//	@Description	Super admin, hoặc manager với dịch vụ phòng mình. Người được gán phải là staff / manager đang hoạt động thuộc phòng ban tiếp nhận dịch vụ (sai → 422); đã phụ trách → 409.
//	@Tags			Admin Service Type
//	@Accept			json
//	@Security		BearerAuth
//	@Param			id		path	int								true	"ID dịch vụ"
//	@Param			body	body	dto.AddServiceAssigneeRequest	true	"Cán bộ được gán"
//	@Success		204
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Cán bộ (staff), tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có dịch vụ (hoặc không thuộc phòng của manager)"
//	@Failure		409	{object}	apperr.Response	"Đã phụ trách, phòng ban đã xóa hoặc dịch vụ vừa đổi phòng"
//	@Failure		422	{object}	apperr.Response	"Cán bộ không hợp lệ (không tồn tại, bị khóa, khác phòng, super admin)"
//	@Router			/admin/service-types/{id}/assignees [post]
func (h *AdminServiceAssigneeHandler) Add(c *echo.Context) error {
	viewer, err := currentStaff(c)
	if err != nil {
		return err
	}
	id, err := pathID(c, "id", msgServiceNotFound)
	if err != nil {
		return err
	}
	var req dto.AddServiceAssigneeRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	if err := h.svc.Add(c.Request().Context(), viewer, id, req.StaffAccountID); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// Remove godoc
//
//	@Summary		Bỏ cán bộ phụ trách dịch vụ
//	@Description	Super admin, hoặc manager với dịch vụ phòng mình. Cán bộ không phụ trách dịch vụ này → 404.
//	@Tags			Admin Service Type
//	@Security		BearerAuth
//	@Param			id				path	int	true	"ID dịch vụ"
//	@Param			staffAccountId	path	int	true	"ID cán bộ"
//	@Success		204
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Cán bộ (staff), tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có dịch vụ hoặc cán bộ không phụ trách dịch vụ"
//	@Router			/admin/service-types/{id}/assignees/{staffAccountId} [delete]
func (h *AdminServiceAssigneeHandler) Remove(c *echo.Context) error {
	viewer, err := currentStaff(c)
	if err != nil {
		return err
	}
	id, err := pathID(c, "id", msgServiceNotFound)
	if err != nil {
		return err
	}
	staffID, err := pathID(c, "staffAccountId", "Cán bộ không phụ trách dịch vụ này")
	if err != nil {
		return err
	}
	if err := h.svc.Remove(c.Request().Context(), viewer, id, staffID); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
