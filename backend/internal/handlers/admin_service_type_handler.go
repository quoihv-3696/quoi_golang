package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

const msgServiceNotFound = "Không tìm thấy dịch vụ"

type AdminServiceTypeHandler struct {
	svc *services.ServiceTypeService
}

func NewAdminServiceTypeHandler(svc *services.ServiceTypeService) *AdminServiceTypeHandler {
	return &AdminServiceTypeHandler{svc: svc}
}

// List godoc
//
//	@Summary		Danh sách dịch vụ
//	@Description	Xếp theo mã. Super admin thấy mọi dịch vụ; manager chỉ thấy dịch vụ phòng mình (lọc phòng khác hoặc chưa thuộc phòng nào thì rỗng).
//	@Tags			Admin Service Type
//	@Produce		json
//	@Security		BearerAuth
//	@Param			page			query		int		false	"Trang, mặc định 1"
//	@Param			size			query		int		false	"Số dòng mỗi trang, mặc định 20, tối đa 100"
//	@Param			q				query		string	false	"Mã hoặc tên chứa chuỗi này (không phân biệt hoa thường)"
//	@Param			category_id		query		int		false	"Lọc theo nhóm dịch vụ"
//	@Param			department_id	query		int		false	"Lọc theo phòng ban tiếp nhận"
//	@Param			is_active		query		bool	false	"true = đang nhận hồ sơ, false = đang tắt"
//	@Success		200				{object}	dto.ServiceTypeListResponse
//	@Failure		401				{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403				{object}	apperr.Response	"Cán bộ (staff), tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		422				{object}	apperr.Response	"Tham số lọc / phân trang không hợp lệ"
//	@Router			/admin/service-types [get]
func (h *AdminServiceTypeHandler) List(c *echo.Context) error {
	viewer, err := currentStaff(c)
	if err != nil {
		return err
	}
	page, err := pagination.Parse(c)
	if err != nil {
		return err
	}
	q := services.ServiceTypeQuery{Q: c.QueryParam("q")}
	if q.CategoryID, err = queryID(c, "category_id"); err != nil {
		return err
	}
	if q.DepartmentID, err = queryID(c, "department_id"); err != nil {
		return err
	}
	if q.IsActive, err = queryBool(c, "is_active"); err != nil {
		return err
	}
	rows, total, err := h.svc.List(c.Request().Context(), viewer, q, page)
	if err != nil {
		return err
	}
	items := make([]dto.ServiceTypeSummary, len(rows))
	for i, row := range rows {
		items[i] = dto.NewServiceTypeSummary(row)
	}
	return c.JSON(http.StatusOK, dto.ServiceTypeListResponse(pagination.NewList(items, page, total)))
}

// Get godoc
//
//	@Summary		Chi tiết dịch vụ
//	@Description	Kèm mô tả, ghi chú hồ sơ và định nghĩa form (form_fields). Manager chỉ xem được dịch vụ phòng mình; phòng khác hoặc đã xóa trả 404.
//	@Tags			Admin Service Type
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		int	true	"ID dịch vụ"
//	@Success		200	{object}	dto.ServiceTypeResponse
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Cán bộ (staff), tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có dịch vụ (hoặc không thuộc phòng của manager)"
//	@Router			/admin/service-types/{id} [get]
func (h *AdminServiceTypeHandler) Get(c *echo.Context) error {
	viewer, err := currentStaff(c)
	if err != nil {
		return err
	}
	id, err := pathID(c, "id", msgServiceNotFound)
	if err != nil {
		return err
	}
	row, err := h.svc.Get(c.Request().Context(), viewer, id)
	if err != nil {
		return err
	}
	return respondServiceType(c, http.StatusOK, row)
}

// Create godoc
//
//	@Summary		Tạo dịch vụ
//	@Description	Chỉ super admin. form_fields: tối đa 20 trường {key, label, type, required, active, help, options, max_length, min, max, multiple}; key snake_case không trùng; ràng buộc phải hợp với loại (options chỉ select, max_length chỉ text / textarea, min / max chỉ number, multiple chỉ file). Lỗi trả theo "form_fields[i].<thuộc tính>".
//	@Tags			Admin Service Type
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dto.ServiceTypeRequest	true	"Thông tin dịch vụ và định nghĩa form"
//	@Success		201		{object}	dto.ServiceTypeResponse
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		409		{object}	apperr.Response	"Mã đã dùng"
//	@Failure		422		{object}	apperr.Response	"Dữ liệu không hợp lệ theo từng trường, nhóm / phòng ban không tồn tại"
//	@Router			/admin/service-types [post]
func (h *AdminServiceTypeHandler) Create(c *echo.Context) error {
	var req dto.ServiceTypeRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	row, err := h.svc.Create(c.Request().Context(), req)
	if err != nil {
		return err
	}
	return respondServiceType(c, http.StatusCreated, row)
}

// Update godoc
//
//	@Summary		Sửa dịch vụ
//	@Description	Chỉ super admin. Thay toàn bộ, kể cả form_fields (quy tắc như khi tạo). Bắt buộc gửi updated_at đã đọc: dịch vụ bị sửa ở nơi khác sau lúc đọc → 409. Đổi phòng ban thì mọi cán bộ phụ trách cũ bị bỏ; hồ sơ đã nộp vẫn do phòng cũ xử lý.
//	@Tags			Admin Service Type
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		int								true	"ID dịch vụ"
//	@Param			body	body		dto.UpdateServiceTypeRequest	true	"Thông tin dịch vụ, định nghĩa form, updated_at đã đọc"
//	@Success		200		{object}	dto.ServiceTypeResponse
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		404		{object}	apperr.Response	"Không có dịch vụ"
//	@Failure		409		{object}	apperr.Response	"Dịch vụ vừa được sửa ở nơi khác hoặc mã đã dùng (409 stale_update khi bị sửa ở nơi khác; 409 conflict cho vi phạm luật)"
//	@Failure		422		{object}	apperr.Response	"Dữ liệu không hợp lệ theo từng trường (kể cả thiếu updated_at)"
//	@Router			/admin/service-types/{id} [put]
func (h *AdminServiceTypeHandler) Update(c *echo.Context) error {
	id, err := pathID(c, "id", msgServiceNotFound)
	if err != nil {
		return err
	}
	var req dto.UpdateServiceTypeRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	row, err := h.svc.Update(c.Request().Context(), id, req)
	if err != nil {
		return err
	}
	return respondServiceType(c, http.StatusOK, row)
}

// Delete godoc
//
//	@Summary		Xóa dịch vụ
//	@Description	Chỉ super admin, xóa mềm. Còn hồ sơ chưa trả kết quả → 409 (tắt dịch vụ để không nhận hồ sơ mới). Xóa được thì mọi cán bộ phụ trách bị bỏ; mã dùng lại được.
//	@Tags			Admin Service Type
//	@Security		BearerAuth
//	@Param			id	path	int	true	"ID dịch vụ"
//	@Success		204
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có dịch vụ"
//	@Failure		409	{object}	apperr.Response	"Còn hồ sơ chưa trả kết quả"
//	@Router			/admin/service-types/{id} [delete]
func (h *AdminServiceTypeHandler) Delete(c *echo.Context) error {
	id, err := pathID(c, "id", msgServiceNotFound)
	if err != nil {
		return err
	}
	if err := h.svc.Delete(c.Request().Context(), id); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

func respondServiceType(c *echo.Context, status int, row *repository.ServiceTypeRow) error {
	res, err := dto.NewServiceTypeResponse(*row)
	if err != nil {
		return err
	}
	return c.JSON(status, res)
}
