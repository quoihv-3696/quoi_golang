package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// AdminChatHandler là API chat nội bộ của cán bộ (mọi role). Không quyền / không có thread đều 404.
type AdminChatHandler struct {
	svc *services.ChatService
}

func NewAdminChatHandler(svc *services.ChatService) *AdminChatHandler {
	return &AdminChatHandler{svc: svc}
}

func chatThreadRef(r *services.ChatOpenResult) dto.ChatThreadRef {
	ref := dto.ChatThreadRef{ID: r.Thread.ID, Kind: string(r.Thread.Kind), ApplicationID: r.Thread.ApplicationID}
	if r.Peer != nil {
		ref.Peer = &dto.ChatPeer{ID: r.Peer.ID, FullName: r.Peer.FullName}
	}
	if r.ApplicationCode != "" {
		code := r.ApplicationCode
		ref.ApplicationCode = &code
	}
	return ref
}

// ListThreads godoc
//
//	@Summary		Danh sách cuộc trò chuyện của tôi
//	@Description	Thread 1-1 tôi tham gia và thread hồ sơ tôi theo dõi mà hồ sơ còn trong phạm vi xem của tôi; chỉ thread đã có tin nhắn. Tin mới nhất trước.
//	@Tags			Admin Chat
//	@Produce		json
//	@Security		BearerAuth
//	@Param			page	query		int	false	"Trang, mặc định 1"
//	@Param			size	query		int	false	"Số dòng mỗi trang, mặc định 20, tối đa 100"
//	@Success		200		{object}	dto.ChatThreadListResponse
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Tài khoản bị khóa hoặc phải đổi mật khẩu trước"
//	@Failure		422		{object}	apperr.Response	"Tham số phân trang không hợp lệ"
//	@Router			/admin/chat/threads [get]
func (h *AdminChatHandler) ListThreads(c *echo.Context) error {
	staff, err := currentStaff(c)
	if err != nil {
		return err
	}
	page, err := pagination.Parse(c)
	if err != nil {
		return err
	}
	rows, total, err := h.svc.ListThreads(c.Request().Context(), staff, page)
	if err != nil {
		return err
	}
	items := make([]dto.ChatThreadResponse, 0, len(rows))
	for _, r := range rows {
		item := dto.ChatThreadResponse{ID: r.ID, Kind: string(r.Kind), ApplicationID: r.ApplicationID,
			ApplicationCode: r.ApplicationCode, UnreadCount: r.UnreadCount}
		if r.PeerID != nil && r.PeerName != nil {
			item.Peer = &dto.ChatPeer{ID: *r.PeerID, FullName: *r.PeerName}
		}
		if r.LastMessageID != nil && r.LastSenderID != nil && r.LastBody != nil && r.LastCreatedAt != nil {
			item.LastMessage = dto.ChatLastMessage{ID: *r.LastMessageID, SenderID: *r.LastSenderID, Body: *r.LastBody,
				CreatedAt: *r.LastCreatedAt}
		}
		items = append(items, item)
	}
	list := pagination.NewList(items, page, total)
	return c.JSON(http.StatusOK, dto.ChatThreadListResponse{Data: list.Data, Meta: list.Meta})
}

// OpenDirect godoc
//
//	@Summary		Mở cuộc trò chuyện 1-1
//	@Description	Lấy hoặc tạo thread 1-1 với một cán bộ đang hoạt động (khác mình). 201 khi mới tạo, 200 khi đã có.
//	@Tags			Admin Chat
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dto.OpenDirectChatRequest	true	"staff_account_id bắt buộc"
//	@Success		200		{object}	dto.ChatThreadRef
//	@Success		201		{object}	dto.ChatThreadRef
//	@Failure		400		{object}	apperr.Response	"Body không phải JSON hợp lệ"
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Tài khoản bị khóa hoặc phải đổi mật khẩu trước"
//	@Failure		404		{object}	apperr.Response	"Không có cán bộ này hoặc cán bộ đã bị khóa / xóa"
//	@Failure		422		{object}	apperr.Response	"Thiếu staff_account_id hoặc trùng chính mình"
//	@Router			/admin/chat/threads/direct [post]
func (h *AdminChatHandler) OpenDirect(c *echo.Context) error {
	staff, err := currentStaff(c)
	if err != nil {
		return err
	}
	var req dto.OpenDirectChatRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	if req.StaffAccountID == 0 {
		return apperr.Invalid("staff_account_id", "Chọn cán bộ cần nhắn tin")
	}
	res, err := h.svc.OpenDirect(c.Request().Context(), staff, req.StaffAccountID)
	if err != nil {
		return err
	}
	return c.JSON(openStatus(res), chatThreadRef(res))
}

// OpenApplicationThread godoc
//
//	@Summary		Mở cuộc trò chuyện của hồ sơ
//	@Description	Lấy hoặc tạo thread của hồ sơ (mỗi hồ sơ một thread); người mở thành participant. Hồ sơ ngoài phạm vi xem, đã xóa hoặc không có là 404.
//	@Tags			Admin Chat
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		int	true	"ID hồ sơ"
//	@Success		200	{object}	dto.ChatThreadRef
//	@Success		201	{object}	dto.ChatThreadRef
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Tài khoản bị khóa hoặc phải đổi mật khẩu trước"
//	@Failure		404	{object}	apperr.Response	"Không có hồ sơ này trong phạm vi xem"
//	@Router			/admin/applications/{id}/chat-thread [post]
func (h *AdminChatHandler) OpenApplicationThread(c *echo.Context) error {
	staff, err := currentStaff(c)
	if err != nil {
		return err
	}
	id, err := pathID(c, "id", "Không tìm thấy hồ sơ")
	if err != nil {
		return err
	}
	res, err := h.svc.OpenApplicationThread(c.Request().Context(), staff, id)
	if err != nil {
		return err
	}
	return c.JSON(openStatus(res), chatThreadRef(res))
}

func openStatus(r *services.ChatOpenResult) int {
	if r.Created {
		return http.StatusCreated
	}
	return http.StatusOK
}
