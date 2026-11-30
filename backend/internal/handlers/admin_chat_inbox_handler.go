package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
)

// MarkRead godoc
//
//	@Summary		Đánh dấu đã đọc
//	@Description	Đặt mốc đã đọc tới last_read_message_id; chỉ tăng (mốc nhỏ hơn mốc hiện tại bị bỏ qua) và không vượt tin mới nhất của thread.
//	@Tags			Admin Chat
//	@Accept			json
//	@Security		BearerAuth
//	@Param			id		path	int						true	"ID thread"
//	@Param			body	body	dto.MarkChatReadRequest	true	"last_read_message_id bắt buộc, ≥ 1"
//	@Success		204
//	@Failure		400	{object}	apperr.Response	"Body không phải JSON hợp lệ"
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Tài khoản bị khóa hoặc phải đổi mật khẩu trước"
//	@Failure		404	{object}	apperr.Response	"Không có thread này hoặc không có quyền"
//	@Failure		422	{object}	apperr.Response	"Thiếu last_read_message_id hoặc < 1"
//	@Router			/admin/chat/threads/{id}/read [put]
func (h *AdminChatHandler) MarkRead(c *echo.Context) error {
	staff, err := currentStaff(c)
	if err != nil {
		return err
	}
	id, err := pathID(c, "id", msgChatThread404)
	if err != nil {
		return err
	}
	var req dto.MarkChatReadRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	if req.LastReadMessageID == nil || *req.LastReadMessageID < 1 {
		return apperr.Invalid("last_read_message_id", "Bắt buộc, là số nguyên từ 1")
	}
	if err := h.svc.MarkRead(c.Request().Context(), staff, id, *req.LastReadMessageID); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// UnreadCount godoc
//
//	@Summary		Tổng tin chưa đọc
//	@Description	Tổng tin của người khác chưa đọc trong mọi thread còn quyền xem (số trên badge chat).
//	@Tags			Admin Chat
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	dto.ChatUnreadResponse
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Tài khoản bị khóa hoặc phải đổi mật khẩu trước"
//	@Router			/admin/chat/unread-count [get]
func (h *AdminChatHandler) UnreadCount(c *echo.Context) error {
	staff, err := currentStaff(c)
	if err != nil {
		return err
	}
	n, err := h.svc.UnreadCount(c.Request().Context(), staff)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, dto.ChatUnreadResponse{Total: n})
}

// Contacts godoc
//
//	@Summary		Danh bạ chat
//	@Description	Cán bộ đang hoạt động, mọi vai trò, trừ mình; tối đa 20, tìm theo họ tên / email. Tối đa 60 lần / phút mỗi cán bộ.
//	@Tags			Admin Chat
//	@Produce		json
//	@Security		BearerAuth
//	@Param			q	query		string	false	"Từ khóa họ tên / email"
//	@Success		200	{object}	dto.ChatContactListResponse
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Tài khoản bị khóa hoặc phải đổi mật khẩu trước"
//	@Failure		422	{object}	apperr.Response	"Từ khóa không hợp lệ"
//	@Failure		429	{object}	apperr.Response	"Tra cứu quá nhanh (kèm Retry-After)"
//	@Router			/admin/chat/contacts [get]
func (h *AdminChatHandler) Contacts(c *echo.Context) error {
	staff, err := currentStaff(c)
	if err != nil {
		return err
	}
	rows, err := h.svc.Contacts(c.Request().Context(), staff, c.QueryParam("q"))
	if err != nil {
		return err
	}
	items := make([]dto.ChatContactResponse, 0, len(rows))
	for _, r := range rows {
		items = append(items, dto.ChatContactResponse{ID: r.ID, FullName: r.FullName, Email: r.Email,
			Role: string(r.Role), DepartmentName: r.DepartmentName})
	}
	return c.JSON(http.StatusOK, dto.ChatContactListResponse{Data: items})
}
