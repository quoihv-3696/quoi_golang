package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

const msgStaffNotFound = "Không tìm thấy cán bộ"

// AdminStaffAccountHandler là API super admin quản lý tài khoản cán bộ.
type AdminStaffAccountHandler struct {
	svc *services.StaffAccountAdminService
}

func NewAdminStaffAccountHandler(svc *services.StaffAccountAdminService) *AdminStaffAccountHandler {
	return &AdminStaffAccountHandler{svc: svc}
}

// List godoc
//
//	@Summary		Danh sách cán bộ
//	@Description	Chỉ super admin, theo họ tên. q tìm theo họ tên (không dấu, không phân biệt hoa thường) hoặc email.
//	@Tags			Admin Staff Account
//	@Produce		json
//	@Security		BearerAuth
//	@Param			page			query		int		false	"Trang, mặc định 1"
//	@Param			size			query		int		false	"Số dòng mỗi trang, mặc định 20, tối đa 100"
//	@Param			role			query		string	false	"Lọc theo vai trò"		Enums(staff, manager, super_admin)
//	@Param			status			query		string	false	"Lọc theo trạng thái"	Enums(active, locked)
//	@Param			department_id	query		int		false	"Lọc theo phòng ban"
//	@Param			q				query		string	false	"Họ tên hoặc email chứa chuỗi này"
//	@Success		200				{object}	dto.AdminStaffAccountListResponse
//	@Failure		401				{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403				{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		422				{object}	apperr.Response	"Tham số lọc / phân trang không hợp lệ"
//	@Router			/admin/staff-accounts [get]
func (h *AdminStaffAccountHandler) List(c *echo.Context) error {
	page, err := pagination.Parse(c)
	if err != nil {
		return err
	}
	q := dto.StaffAccountListQuery{Role: c.QueryParam("role"), Status: c.QueryParam("status"), Q: c.QueryParam("q")}
	if q.DepartmentID, err = queryID(c, "department_id"); err != nil {
		return err
	}
	rows, total, err := h.svc.List(c.Request().Context(), q, page)
	if err != nil {
		return err
	}
	items := make([]dto.AdminStaffAccountResponse, len(rows))
	for i, row := range rows {
		items[i] = dto.NewAdminStaffAccountResponse(row)
	}
	return c.JSON(http.StatusOK, dto.AdminStaffAccountListResponse(pagination.NewList(items, page, total)))
}

// Get godoc
//
//	@Summary		Chi tiết cán bộ
//	@Description	Kèm phòng ban, có phải trưởng phòng không (is_leader) và số hồ sơ chưa trả kết quả đang giữ (open_applications).
//	@Tags			Admin Staff Account
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		int	true	"ID cán bộ"
//	@Success		200	{object}	dto.AdminStaffAccountResponse
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có cán bộ (hoặc đã xóa)"
//	@Router			/admin/staff-accounts/{id} [get]
func (h *AdminStaffAccountHandler) Get(c *echo.Context) error {
	id, err := pathID(c, "id", msgStaffNotFound)
	if err != nil {
		return err
	}
	row, err := h.svc.Get(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, dto.NewAdminStaffAccountResponse(*row))
}

// Create godoc
//
//	@Summary		Tạo cán bộ
//	@Description	Chỉ super admin. Email lưu chữ thường. department_id bắt buộc với staff / manager (phòng ban phải tồn tại, chưa xóa), phải null với super_admin. Tài khoản bị bắt đổi mật khẩu ở lần đăng nhập đầu (must_change_password = true). Sau khi tạo, backend xếp email thông tin đăng nhập (tên đăng nhập, mật khẩu tạm, link đăng nhập) gửi tới email tài khoản; gửi bất đồng bộ, lỗi gửi không ảnh hưởng response.
//	@Tags			Admin Staff Account
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dto.CreateStaffAccountRequest	true	"Thông tin cán bộ và mật khẩu tạm"
//	@Success		201		{object}	dto.AdminStaffAccountResponse
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		409		{object}	apperr.Response	"Email đã dùng (fields.email)"
//	@Failure		422		{object}	apperr.Response	"Dữ liệu không hợp lệ theo từng trường (kể cả phòng ban sai)"
//	@Router			/admin/staff-accounts [post]
func (h *AdminStaffAccountHandler) Create(c *echo.Context) error {
	var req dto.CreateStaffAccountRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	row, err := h.svc.Create(c.Request().Context(), req)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, dto.NewAdminStaffAccountResponse(*row))
}

// Update godoc
//
//	@Summary		Sửa cán bộ
//	@Description	Chỉ super admin. Thay toàn bộ thông tin, vai trò và phòng ban (email không đổi). Đổi phòng ban theo luật chuyển phòng: còn giữ hồ sơ chưa trả kết quả hoặc đang là trưởng phòng cũ → 409; phân công dịch vụ cũ bị bỏ. Trưởng phòng không đổi được thành staff / super_admin (409). Không tự đổi vai trò của mình (422). Không hạ vai trò super admin cuối cùng đang hoạt động (409). Bắt buộc gửi updated_at đã đọc.
//	@Tags			Admin Staff Account
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		int								true	"ID cán bộ"
//	@Param			body	body		dto.UpdateStaffAccountRequest	true	"Thông tin, vai trò, phòng ban và updated_at đã đọc"
//	@Success		200		{object}	dto.AdminStaffAccountResponse
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		404		{object}	apperr.Response	"Không có cán bộ"
//	@Failure		409		{object}	apperr.Response	"Vừa được sửa ở nơi khác, còn hồ sơ chưa trả, đang là trưởng phòng, hoặc là super admin cuối cùng (409 stale_update khi bị sửa ở nơi khác; 409 conflict cho vi phạm luật)"
//	@Failure		422		{object}	apperr.Response	"Dữ liệu không hợp lệ theo từng trường (kể cả thiếu updated_at, tự đổi vai trò)"
//	@Router			/admin/staff-accounts/{id} [put]
func (h *AdminStaffAccountHandler) Update(c *echo.Context) error {
	actor, err := currentStaff(c)
	if err != nil {
		return err
	}
	id, err := pathID(c, "id", msgStaffNotFound)
	if err != nil {
		return err
	}
	var req dto.UpdateStaffAccountRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	row, err := h.svc.Update(c.Request().Context(), actor.ID, id, req)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, dto.NewAdminStaffAccountResponse(*row))
}
