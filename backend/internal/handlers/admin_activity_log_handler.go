package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

type AdminActivityLogHandler struct {
	svc *services.ActivityLogService
}

func NewAdminActivityLogHandler(svc *services.ActivityLogService) *AdminActivityLogHandler {
	return &AdminActivityLogHandler{svc: svc}
}

// List godoc
//
//	@Summary		Danh sách nhật ký hoạt động
//	@Description	Mới nhất trước. Ngày from / to theo giờ Việt Nam (UTC+7), to tính cả ngày đó. actor_* là null khi không xác định được người thực hiện (vd. đăng nhập sai). Chỉ super admin.
//	@Tags			Admin Activity Log
//	@Produce		json
//	@Security		BearerAuth
//	@Param			page		query		int		false	"Trang, mặc định 1"
//	@Param			size		query		int		false	"Số dòng mỗi trang, mặc định 20, tối đa 100"
//	@Param			action		query		string	false	"Mã hành động (xem /admin/activity-logs/actions)"
//	@Param			actor_type	query		string	false	"Loại tài khoản thực hiện"	Enums(citizen, staff)
//	@Param			actor_id	query		int		false	"ID người thực hiện, bắt buộc kèm actor_type (ID công dân và cán bộ có thể trùng)"
//	@Param			entity_type	query		string	false	"Loại đối tượng, vd. staff_account"
//	@Param			q			query		string	false	"Tên người thực hiện chứa chuỗi này (không phân biệt hoa thường)"
//	@Param			from		query		string	false	"Từ ngày YYYY-MM-DD"
//	@Param			to			query		string	false	"Đến ngày YYYY-MM-DD (tính cả ngày này)"
//	@Success		200			{object}	dto.ActivityLogListResponse
//	@Failure		401			{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403			{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		503			{object}	apperr.Response	"Không kiểm tra được phiên đăng nhập (Redis)"
//	@Failure		422			{object}	apperr.Response	"Tham số lọc / phân trang sai định dạng, from sau to, hoặc actor_id thiếu actor_type"
//	@Router			/admin/activity-logs [get]
func (h *AdminActivityLogHandler) List(c *echo.Context) error {
	page, err := pagination.Parse(c)
	if err != nil {
		return err
	}
	var q dto.ActivityLogListQuery
	if err := echo.BindQueryParams(c, &q); err != nil {
		return err
	}
	logs, total, err := h.svc.List(c.Request().Context(), q, page)
	if err != nil {
		return err
	}
	items := make([]dto.ActivityLogResponse, len(logs))
	for i, l := range logs {
		items[i] = dto.NewActivityLogResponse(l)
	}
	return c.JSON(http.StatusOK, dto.ActivityLogListResponse(pagination.NewList(items, page, total)))
}

// Actions godoc
//
//	@Summary		Danh mục hành động của nhật ký
//	@Description	Mã hành động kèm nhãn tiếng Việt, theo thứ tự hiển thị; dùng cho bộ lọc và cột "Hành động". Chỉ super admin.
//	@Tags			Admin Activity Log
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	dto.ActivityActionListResponse
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		503	{object}	apperr.Response	"Không kiểm tra được phiên đăng nhập (Redis)"
//	@Router			/admin/activity-logs/actions [get]
func (h *AdminActivityLogHandler) Actions(c *echo.Context) error {
	actions := models.ActivityActions()
	res := make([]dto.ActivityActionResponse, len(actions))
	for i, a := range actions {
		res[i] = dto.ActivityActionResponse{Code: a.Code, Label: a.Label}
	}
	return c.JSON(http.StatusOK, dto.ActivityActionListResponse{Data: res})
}

// Purge godoc
//
//	@Summary		Xóa nhật ký cũ
//	@Description	Xóa nhật ký tạo trước 00:00 (giờ Việt Nam) ngày before. Chỉ nhận ngày cách hôm nay ít nhất 30 ngày. Lần xóa được ghi lại (activity_log.purge) trong cùng transaction. Chỉ super admin.
//	@Tags			Admin Activity Log
//	@Produce		json
//	@Security		BearerAuth
//	@Param			before	query		string	true	"Xóa log trước ngày này, YYYY-MM-DD"
//	@Success		200		{object}	dto.PurgeActivityLogsResponse
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		422		{object}	apperr.Response	"Thiếu / sai định dạng before, hoặc before chưa cũ hơn 30 ngày"
//	@Failure		503		{object}	apperr.Response	"Không kiểm tra được phiên đăng nhập (Redis)"
//	@Router			/admin/activity-logs [delete]
func (h *AdminActivityLogHandler) Purge(c *echo.Context) error {
	deleted, err := h.svc.Purge(c.Request().Context(), c.QueryParam("before"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, dto.PurgeActivityLogsResponse{Deleted: deleted})
}
