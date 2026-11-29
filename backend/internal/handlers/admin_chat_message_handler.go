package handlers

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

const msgChatThread404 = "Không tìm thấy cuộc trò chuyện"

func chatMessageResponse(r repository.ChatMessageRow) dto.ChatMessageResponse {
	return dto.ChatMessageResponse{ID: r.ID, ThreadID: r.ThreadID, SenderID: r.SenderID, SenderName: r.SenderName,
		Body: r.Body, CreatedAt: r.CreatedAt}
}

// ListMessages godoc
//
//	@Summary		Tin nhắn của cuộc trò chuyện
//	@Description	Mới nhất trước, phân trang keyset: before_id là id nhỏ nhất đã nhận. limit mặc định 50, tối đa 100.
//	@Tags			Admin Chat
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id			path		int	true	"ID thread"
//	@Param			before_id	query		int	false	"Chỉ lấy tin có id nhỏ hơn"
//	@Param			limit		query		int	false	"Số tin, mặc định 50, tối đa 100"
//	@Success		200			{object}	dto.ChatMessageListResponse
//	@Failure		401			{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403			{object}	apperr.Response	"Tài khoản bị khóa hoặc phải đổi mật khẩu trước"
//	@Failure		404			{object}	apperr.Response	"Không có thread này hoặc không có quyền"
//	@Failure		422			{object}	apperr.Response	"before_id / limit không hợp lệ"
//	@Router			/admin/chat/threads/{id}/messages [get]
func (h *AdminChatHandler) ListMessages(c *echo.Context) error {
	staff, err := currentStaff(c)
	if err != nil {
		return err
	}
	id, err := pathID(c, "id", msgChatThread404)
	if err != nil {
		return err
	}
	before, err := queryID(c, "before_id")
	if err != nil {
		return err
	}
	limit, err := chatLimit(c)
	if err != nil {
		return err
	}
	rows, hasMore, err := h.svc.ListMessages(c.Request().Context(), staff, id, before, limit)
	if err != nil {
		return err
	}
	items := make([]dto.ChatMessageResponse, 0, len(rows))
	for _, r := range rows {
		items = append(items, chatMessageResponse(r))
	}
	return c.JSON(http.StatusOK, dto.ChatMessageListResponse{Data: items, HasMore: hasMore})
}

// chatLimit đọc ?limit (mặc định 50, 1..100).
func chatLimit(c *echo.Context) (int, error) {
	v := c.QueryParam("limit")
	if v == "" {
		return services.ChatDefaultLimit, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > services.ChatMaxLimit {
		return 0, apperr.Invalid("limit", "phải là số nguyên từ 1 đến "+strconv.Itoa(services.ChatMaxLimit))
	}
	return n, nil
}

// Send godoc
//
//	@Summary		Gửi tin nhắn
//	@Description	Nội dung được trim; 1–2000 ký tự, tối đa 8000 byte, không ký tự điều khiển (trừ xuống dòng, tab) và không ký tự định hướng bidi. Tối đa 30 tin / phút mỗi cán bộ.
//	@Tags			Admin Chat
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		int							true	"ID thread"
//	@Param			body	body		dto.SendChatMessageRequest	true	"body bắt buộc"
//	@Success		201		{object}	dto.ChatMessageResponse
//	@Failure		400		{object}	apperr.Response	"Body không phải JSON hợp lệ"
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Tài khoản bị khóa hoặc phải đổi mật khẩu trước"
//	@Failure		404		{object}	apperr.Response	"Không có thread này hoặc không có quyền"
//	@Failure		422		{object}	apperr.Response	"Nội dung rỗng, quá dài hoặc chứa ký tự không hợp lệ"
//	@Failure		429		{object}	apperr.Response	"Gửi quá nhanh (kèm Retry-After)"
//	@Router			/admin/chat/threads/{id}/messages [post]
func (h *AdminChatHandler) Send(c *echo.Context) error {
	staff, err := currentStaff(c)
	if err != nil {
		return err
	}
	id, err := pathID(c, "id", msgChatThread404)
	if err != nil {
		return err
	}
	var req dto.SendChatMessageRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	msg, err := h.svc.Send(c.Request().Context(), staff, id, req.Body)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, chatMessageResponse(*msg))
}
