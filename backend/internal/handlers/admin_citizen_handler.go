package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

const msgCitizenNotFound = "Không tìm thấy công dân"

// AdminCitizenHandler là API super admin quản lý tài khoản công dân.
type AdminCitizenHandler struct {
	svc *services.CitizenAdminService
}

func NewAdminCitizenHandler(svc *services.CitizenAdminService) *AdminCitizenHandler {
	return &AdminCitizenHandler{svc: svc}
}

// List godoc
//
//	@Summary		Danh sách công dân
//	@Description	Chỉ super admin, mới tạo trước. q tìm theo họ tên (không dấu, không phân biệt hoa thường), CCCD, email hoặc SĐT.
//	@Tags			Admin Citizen
//	@Produce		json
//	@Security		BearerAuth
//	@Param			page	query		int		false	"Trang, mặc định 1"
//	@Param			size	query		int		false	"Số dòng mỗi trang, mặc định 20, tối đa 100"
//	@Param			status	query		string	false	"Lọc theo trạng thái"	Enums(active, locked)
//	@Param			q		query		string	false	"Họ tên, CCCD, email hoặc SĐT chứa chuỗi này"
//	@Success		200		{object}	dto.AdminCitizenListResponse
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		422		{object}	apperr.Response	"Tham số lọc / phân trang không hợp lệ"
//	@Router			/admin/citizens [get]
func (h *AdminCitizenHandler) List(c *echo.Context) error {
	page, err := pagination.Parse(c)
	if err != nil {
		return err
	}
	rows, total, err := h.svc.List(c.Request().Context(), dto.CitizenListQuery{Status: c.QueryParam("status"), Q: c.QueryParam("q")}, page)
	if err != nil {
		return err
	}
	items := make([]dto.AdminCitizenResponse, len(rows))
	for i := range rows {
		items[i] = dto.NewAdminCitizenResponse(&rows[i])
	}
	return c.JSON(http.StatusOK, dto.AdminCitizenListResponse(pagination.NewList(items, page, total)))
}

// Get godoc
//
//	@Summary		Chi tiết công dân
//	@Description	Kèm số hồ sơ đã nộp và số hồ sơ chưa trả kết quả.
//	@Tags			Admin Citizen
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		int	true	"ID công dân"
//	@Success		200	{object}	dto.AdminCitizenDetailResponse
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có công dân (hoặc đã xóa)"
//	@Router			/admin/citizens/{id} [get]
func (h *AdminCitizenHandler) Get(c *echo.Context) error {
	id, err := pathID(c, "id", msgCitizenNotFound)
	if err != nil {
		return err
	}
	citizen, total, open, err := h.svc.Get(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, dto.AdminCitizenDetailResponse{AdminCitizenResponse: dto.NewAdminCitizenResponse(citizen),
		ApplicationCount: total, OpenApplications: open})
}

// Create godoc
//
//	@Summary		Tạo công dân
//	@Description	Chỉ super admin. Kiểm như tự đăng ký (CCCD 12 số, mật khẩu 8–72 byte...). Tài khoản bị bắt đổi mật khẩu ở lần đăng nhập đầu (must_change_password = true). Sau khi tạo, backend xếp email thông tin đăng nhập (tên đăng nhập, mật khẩu tạm, link đăng nhập) gửi tới email tài khoản; gửi bất đồng bộ, lỗi gửi không ảnh hưởng response.
//	@Tags			Admin Citizen
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dto.RegisterCitizenRequest	true	"Thông tin công dân và mật khẩu tạm"
//	@Success		201		{object}	dto.AdminCitizenResponse
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		409		{object}	apperr.Response	"CCCD, email hoặc SĐT đã dùng (fields cho biết ô nào)"
//	@Failure		422		{object}	apperr.Response	"Dữ liệu không hợp lệ theo từng trường"
//	@Router			/admin/citizens [post]
func (h *AdminCitizenHandler) Create(c *echo.Context) error {
	var req dto.RegisterCitizenRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	citizen, err := h.svc.Create(c.Request().Context(), req)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, dto.NewAdminCitizenResponse(citizen))
}

// Update godoc
//
//	@Summary		Sửa công dân
//	@Description	Chỉ super admin. Thay toàn bộ thông tin (không có CCCD, mật khẩu, trạng thái). Bắt buộc gửi updated_at đã đọc: công dân bị sửa ở nơi khác sau lúc đọc → 409.
//	@Tags			Admin Citizen
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		int						true	"ID công dân"
//	@Param			body	body		dto.UpdateCitizenRequest	true	"Thông tin công dân và updated_at đã đọc"
//	@Success		200		{object}	dto.AdminCitizenResponse
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		404		{object}	apperr.Response	"Không có công dân"
//	@Failure		409		{object}	apperr.Response	"Vừa được sửa ở nơi khác, hoặc email / SĐT đã dùng (fields cho biết ô nào) (409 stale_update khi bị sửa ở nơi khác; 409 conflict cho vi phạm luật)"
//	@Failure		422		{object}	apperr.Response	"Dữ liệu không hợp lệ theo từng trường (kể cả thiếu updated_at)"
//	@Router			/admin/citizens/{id} [put]
func (h *AdminCitizenHandler) Update(c *echo.Context) error {
	id, err := pathID(c, "id", msgCitizenNotFound)
	if err != nil {
		return err
	}
	var req dto.UpdateCitizenRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	citizen, err := h.svc.Update(c.Request().Context(), id, req)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, dto.NewAdminCitizenResponse(citizen))
}
