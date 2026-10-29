package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

type AdminDepartmentStaffHandler struct {
	svc *services.DepartmentMembershipService
}

func NewAdminDepartmentStaffHandler(svc *services.DepartmentMembershipService) *AdminDepartmentStaffHandler {
	return &AdminDepartmentStaffHandler{svc: svc}
}

// Members godoc
//
//	@Summary		Cán bộ trong phòng ban
//	@Description	Trưởng phòng trước, rồi theo họ tên; open_applications là số hồ sơ chưa trả kết quả đang giữ (> 0 thì chưa gỡ / chuyển được). Manager chỉ xem phòng mình.
//	@Tags			Admin Department
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		int	true	"ID phòng ban"
//	@Success		200	{object}	dto.DepartmentMemberListResponse
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Cán bộ (staff), tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có phòng ban (hoặc không phải phòng của manager)"
//	@Router			/admin/departments/{id}/staff [get]
func (h *AdminDepartmentStaffHandler) Members(c *echo.Context) error {
	viewer, err := currentStaff(c)
	if err != nil {
		return err
	}
	id, err := pathID(c, "id", msgDepartmentNotFound)
	if err != nil {
		return err
	}
	rows, err := h.svc.Members(c.Request().Context(), viewer, id)
	if err != nil {
		return err
	}
	items := make([]dto.DepartmentMemberResponse, len(rows))
	for i, row := range rows {
		items[i] = dto.NewDepartmentMemberResponse(row)
	}
	return c.JSON(http.StatusOK, dto.DepartmentMemberListResponse{Data: items})
}

// Candidates godoc
//
//	@Summary		Cán bộ có thể thêm vào phòng ban
//	@Description	Chỉ super admin. Staff / manager chưa xóa không thuộc phòng này, tối đa 20, theo họ tên; department khác null = đang ở phòng khác (thêm sẽ chuyển sang).
//	@Tags			Admin Department
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		int		true	"ID phòng ban"
//	@Param			q		query		string	false	"Họ tên hoặc email chứa chuỗi này"
//	@Param			role	query		string	false	"Chỉ lấy một vai trò"	Enums(staff, manager)
//	@Success		200		{object}	dto.StaffCandidateListResponse
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		404		{object}	apperr.Response	"Không có phòng ban"
//	@Failure		422		{object}	apperr.Response	"q / role không hợp lệ"
//	@Router			/admin/departments/{id}/staff-candidates [get]
func (h *AdminDepartmentStaffHandler) Candidates(c *echo.Context) error {
	id, err := pathID(c, "id", msgDepartmentNotFound)
	if err != nil {
		return err
	}
	rows, err := h.svc.Candidates(c.Request().Context(), id, c.QueryParam("q"), c.QueryParam("role"))
	if err != nil {
		return err
	}
	items := make([]dto.StaffCandidateResponse, len(rows))
	for i, row := range rows {
		items[i] = dto.NewStaffCandidateResponse(row)
	}
	return c.JSON(http.StatusOK, dto.StaffCandidateListResponse{Data: items})
}

// Add godoc
//
//	@Summary		Thêm cán bộ vào phòng ban
//	@Description	Chỉ super admin. Đang ở phòng khác thì chuyển sang: còn giữ hồ sơ chưa trả kết quả hoặc đang làm trưởng phòng cũ → 409; phân công dịch vụ ở phòng cũ bị xóa.
//	@Tags			Admin Department
//	@Accept			json
//	@Security		BearerAuth
//	@Param			id		path	int								true	"ID phòng ban"
//	@Param			body	body	dto.AddDepartmentMemberRequest	true	"Tài khoản cán bộ"
//	@Success		204
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có phòng ban"
//	@Failure		409	{object}	apperr.Response	"Đã thuộc phòng này, còn hồ sơ chưa trả kết quả hoặc đang làm trưởng phòng cũ"
//	@Failure		422	{object}	apperr.Response	"Không có tài khoản cán bộ này hoặc là super admin"
//	@Router			/admin/departments/{id}/staff [post]
func (h *AdminDepartmentStaffHandler) Add(c *echo.Context) error {
	id, err := pathID(c, "id", msgDepartmentNotFound)
	if err != nil {
		return err
	}
	var req dto.AddDepartmentMemberRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	if err := h.svc.Add(c.Request().Context(), id, req.StaffAccountID); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// Remove godoc
//
//	@Summary		Gỡ cán bộ khỏi phòng ban
//	@Description	Chỉ super admin. Còn giữ hồ sơ chưa trả kết quả → 409. Gỡ xong: không thuộc phòng nào, phân công dịch vụ bị xóa, là trưởng phòng thì phòng bỏ trống trưởng phòng.
//	@Tags			Admin Department
//	@Security		BearerAuth
//	@Param			id				path	int	true	"ID phòng ban"
//	@Param			staffAccountId	path	int	true	"ID tài khoản cán bộ"
//	@Success		204
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có phòng ban hoặc cán bộ không thuộc phòng này"
//	@Failure		409	{object}	apperr.Response	"Còn hồ sơ chưa trả kết quả"
//	@Router			/admin/departments/{id}/staff/{staffAccountId} [delete]
func (h *AdminDepartmentStaffHandler) Remove(c *echo.Context) error {
	id, err := pathID(c, "id", msgDepartmentNotFound)
	if err != nil {
		return err
	}
	staffID, err := pathID(c, "staffAccountId", "Cán bộ không thuộc phòng ban này")
	if err != nil {
		return err
	}
	if err := h.svc.Remove(c.Request().Context(), id, staffID); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
