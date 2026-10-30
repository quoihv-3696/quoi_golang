package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

const msgCategoryNotFound = "Không tìm thấy nhóm dịch vụ"

type AdminServiceCategoryHandler struct {
	svc *services.ServiceCategoryService
}

func NewAdminServiceCategoryHandler(svc *services.ServiceCategoryService) *AdminServiceCategoryHandler {
	return &AdminServiceCategoryHandler{svc: svc}
}

// List godoc
//
//	@Summary		Danh sách nhóm dịch vụ
//	@Description	Mọi nhóm chưa xóa (không phân trang), xếp theo sort_order rồi tên, kèm số dịch vụ. Manager xem được để lọc danh sách dịch vụ.
//	@Tags			Admin Service Category
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	dto.ServiceCategoryListResponse
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Cán bộ (staff), tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Router			/admin/service-categories [get]
func (h *AdminServiceCategoryHandler) List(c *echo.Context) error {
	rows, err := h.svc.List(c.Request().Context())
	if err != nil {
		return err
	}
	items := make([]dto.ServiceCategoryResponse, len(rows))
	for i, row := range rows {
		items[i] = dto.NewServiceCategoryResponse(row)
	}
	return c.JSON(http.StatusOK, dto.ServiceCategoryListResponse{Data: items})
}

// Create godoc
//
//	@Summary		Tạo nhóm dịch vụ
//	@Description	Chỉ super admin. Mã không phân biệt hoa thường, không trùng nhóm chưa xóa.
//	@Tags			Admin Service Category
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dto.ServiceCategoryRequest	true	"Mã, tên, mô tả, thứ tự hiển thị"
//	@Success		201		{object}	dto.ServiceCategoryResponse
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		409		{object}	apperr.Response	"Mã đã dùng"
//	@Failure		422		{object}	apperr.Response	"Dữ liệu không hợp lệ theo từng trường"
//	@Router			/admin/service-categories [post]
func (h *AdminServiceCategoryHandler) Create(c *echo.Context) error {
	var req dto.ServiceCategoryRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	row, err := h.svc.Create(c.Request().Context(), req)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, dto.NewServiceCategoryResponse(*row))
}

// Update godoc
//
//	@Summary		Sửa nhóm dịch vụ
//	@Description	Chỉ super admin. Thay toàn bộ; bắt buộc gửi updated_at đã đọc: nhóm bị sửa ở nơi khác sau lúc đọc → 409.
//	@Tags			Admin Service Category
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		int									true	"ID nhóm dịch vụ"
//	@Param			body	body		dto.UpdateServiceCategoryRequest	true	"Mã, tên, mô tả, thứ tự hiển thị, updated_at đã đọc"
//	@Success		200		{object}	dto.ServiceCategoryResponse
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		404		{object}	apperr.Response	"Không có nhóm dịch vụ"
//	@Failure		409		{object}	apperr.Response	"Nhóm vừa được sửa ở nơi khác hoặc mã đã dùng (409 stale_update khi bị sửa ở nơi khác; 409 conflict cho vi phạm luật)"
//	@Failure		422		{object}	apperr.Response	"Dữ liệu không hợp lệ theo từng trường (kể cả thiếu updated_at)"
//	@Router			/admin/service-categories/{id} [put]
func (h *AdminServiceCategoryHandler) Update(c *echo.Context) error {
	id, err := pathID(c, "id", msgCategoryNotFound)
	if err != nil {
		return err
	}
	var req dto.UpdateServiceCategoryRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	row, err := h.svc.Update(c.Request().Context(), id, req)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, dto.NewServiceCategoryResponse(*row))
}

// Delete godoc
//
//	@Summary		Xóa nhóm dịch vụ
//	@Description	Chỉ super admin, xóa mềm. Còn dịch vụ chưa xóa (kể cả đang tắt) → 409.
//	@Tags			Admin Service Category
//	@Security		BearerAuth
//	@Param			id	path	int	true	"ID nhóm dịch vụ"
//	@Success		204
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có nhóm dịch vụ"
//	@Failure		409	{object}	apperr.Response	"Nhóm còn dịch vụ"
//	@Router			/admin/service-categories/{id} [delete]
func (h *AdminServiceCategoryHandler) Delete(c *echo.Context) error {
	id, err := pathID(c, "id", msgCategoryNotFound)
	if err != nil {
		return err
	}
	if err := h.svc.Delete(c.Request().Context(), id); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
