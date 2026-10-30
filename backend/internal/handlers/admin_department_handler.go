package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

const msgDepartmentNotFound = "Không tìm thấy phòng ban"

type AdminDepartmentHandler struct {
	svc *services.DepartmentService
}

func NewAdminDepartmentHandler(svc *services.DepartmentService) *AdminDepartmentHandler {
	return &AdminDepartmentHandler{svc: svc}
}

// List godoc
//
//	@Summary		Danh sách phòng ban
//	@Description	Xếp theo mã. Super admin thấy mọi phòng ban; manager chỉ thấy phòng mình (chưa thuộc phòng nào thì rỗng).
//	@Tags			Admin Department
//	@Produce		json
//	@Security		BearerAuth
//	@Param			page	query		int		false	"Trang, mặc định 1"
//	@Param			size	query		int		false	"Số dòng mỗi trang, mặc định 20, tối đa 100"
//	@Param			q		query		string	false	"Mã hoặc tên chứa chuỗi này (không phân biệt hoa thường)"
//	@Success		200		{object}	dto.DepartmentListResponse
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Cán bộ (staff), tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		422		{object}	apperr.Response	"Tham số phân trang / từ khóa không hợp lệ"
//	@Router			/admin/departments [get]
func (h *AdminDepartmentHandler) List(c *echo.Context) error {
	viewer, err := currentStaff(c)
	if err != nil {
		return err
	}
	page, err := pagination.Parse(c)
	if err != nil {
		return err
	}
	rows, total, err := h.svc.List(c.Request().Context(), viewer, c.QueryParam("q"), page)
	if err != nil {
		return err
	}
	items := make([]dto.DepartmentResponse, len(rows))
	for i, row := range rows {
		items[i] = dto.NewDepartmentResponse(row)
	}
	return c.JSON(http.StatusOK, dto.DepartmentListResponse(pagination.NewList(items, page, total)))
}

// Get godoc
//
//	@Summary		Chi tiết phòng ban
//	@Description	Manager chỉ xem được phòng mình; phòng khác hoặc đã xóa trả 404.
//	@Tags			Admin Department
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		int	true	"ID phòng ban"
//	@Success		200	{object}	dto.DepartmentResponse
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Cán bộ (staff), tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có phòng ban (hoặc không phải phòng của manager)"
//	@Router			/admin/departments/{id} [get]
func (h *AdminDepartmentHandler) Get(c *echo.Context) error {
	viewer, err := currentStaff(c)
	if err != nil {
		return err
	}
	id, err := pathID(c, "id", msgDepartmentNotFound)
	if err != nil {
		return err
	}
	row, err := h.svc.Get(c.Request().Context(), viewer, id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, dto.NewDepartmentResponse(*row))
}

// Create godoc
//
//	@Summary		Tạo phòng ban
//	@Description	Chỉ super admin. leader_id (tùy chọn) phải là manager; đang ở phòng khác thì được chuyển sang (còn giữ hồ sơ chưa trả kết quả hoặc đang làm trưởng phòng khác → 409).
//	@Tags			Admin Department
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dto.DepartmentRequest	true	"Mã, tên, địa chỉ, trưởng phòng"
//	@Success		201		{object}	dto.DepartmentResponse
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		409		{object}	apperr.Response	"Mã đã dùng, trưởng phòng đang làm trưởng phòng khác hoặc chưa chuyển được"
//	@Failure		422		{object}	apperr.Response	"Dữ liệu không hợp lệ theo từng trường"
//	@Router			/admin/departments [post]
func (h *AdminDepartmentHandler) Create(c *echo.Context) error {
	var req dto.DepartmentRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	row, err := h.svc.Create(c.Request().Context(), req)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, dto.NewDepartmentResponse(*row))
}

// Update godoc
//
//	@Summary		Sửa phòng ban
//	@Description	Chỉ super admin. Thay toàn bộ: leader_id null = bỏ trưởng phòng (người đó vẫn là thành viên). Quy tắc trưởng phòng như khi tạo. Bắt buộc gửi updated_at đã đọc: phòng ban bị sửa ở nơi khác sau lúc đọc → 409.
//	@Tags			Admin Department
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		int						true	"ID phòng ban"
//	@Param			body	body		dto.UpdateDepartmentRequest	true	"Mã, tên, địa chỉ, trưởng phòng, updated_at đã đọc"
//	@Success		200		{object}	dto.DepartmentResponse
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		404		{object}	apperr.Response	"Không có phòng ban"
//	@Failure		409		{object}	apperr.Response	"Phòng ban vừa được sửa ở nơi khác, mã đã dùng, hoặc trưởng phòng không đặt được (409 stale_update khi bị sửa ở nơi khác; 409 conflict cho vi phạm luật)"
//	@Failure		422		{object}	apperr.Response	"Dữ liệu không hợp lệ theo từng trường (kể cả thiếu updated_at)"
//	@Router			/admin/departments/{id} [put]
func (h *AdminDepartmentHandler) Update(c *echo.Context) error {
	id, err := pathID(c, "id", msgDepartmentNotFound)
	if err != nil {
		return err
	}
	var req dto.UpdateDepartmentRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	row, err := h.svc.Update(c.Request().Context(), id, req)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, dto.NewDepartmentResponse(*row))
}

// Delete godoc
//
//	@Summary		Xóa phòng ban
//	@Description	Chỉ super admin, xóa mềm. Còn hồ sơ chưa trả kết quả → 409. Xóa được thì mọi cán bộ được gỡ khỏi phòng (kèm phân công dịch vụ), bỏ trống trưởng phòng, dịch vụ của phòng bị tắt (không xóa).
//	@Tags			Admin Department
//	@Security		BearerAuth
//	@Param			id	path	int	true	"ID phòng ban"
//	@Success		204
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có phòng ban"
//	@Failure		409	{object}	apperr.Response	"Còn hồ sơ chưa trả kết quả"
//	@Router			/admin/departments/{id} [delete]
func (h *AdminDepartmentHandler) Delete(c *echo.Context) error {
	id, err := pathID(c, "id", msgDepartmentNotFound)
	if err != nil {
		return err
	}
	if err := h.svc.Delete(c.Request().Context(), id); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
