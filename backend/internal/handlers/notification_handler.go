package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// NotificationHandler là API công dân xem thông báo của mình và cài đặt nhận email.
type NotificationHandler struct {
	svc *services.NotificationService
}

func NewNotificationHandler(svc *services.NotificationService) *NotificationHandler {
	return &NotificationHandler{svc: svc}
}

// currentCitizen là công dân đang đăng nhập do requireCitizen đặt vào context.
func currentCitizen(c *echo.Context) (*models.Citizen, error) {
	citizen, ok := auth.CitizenFrom(c)
	if !ok {
		return nil, apperr.Unauthorized("Chưa đăng nhập")
	}
	return citizen, nil
}

func notificationResponse(r repository.NotificationRow) dto.NotificationResponse {
	return dto.NotificationResponse{ID: r.ID, Type: string(r.Type), Title: r.Title, Body: r.Body,
		ApplicationID: r.ApplicationID, ApplicationCode: r.ApplicationCode, ReadAt: r.ReadAt, CreatedAt: r.CreatedAt}
}

// List godoc
//
//	@Summary		Thông báo của công dân
//	@Description	Mới nhất trước. unread_count là tổng thông báo chưa đọc (không phụ thuộc bộ lọc / trang).
//	@Tags			Citizen Notifications
//	@Produce		json
//	@Security		BearerAuth
//	@Param			page		query		int		false	"Trang, mặc định 1"
//	@Param			size		query		int		false	"Số dòng mỗi trang, mặc định 20, tối đa 100"
//	@Param			unread_only	query		bool	false	"Chỉ thông báo chưa đọc"
//	@Success		200			{object}	dto.NotificationListResponse
//	@Failure		401			{object}	apperr.Response	"Chưa đăng nhập, token không còn hiệu lực, hoặc token cán bộ"
//	@Failure		403			{object}	apperr.Response	"Tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu trước (password_change_required)"
//	@Failure		422			{object}	apperr.Response	"Tham số lọc / phân trang không hợp lệ"
//	@Failure		503			{object}	apperr.Response	"Không kiểm tra được phiên đăng nhập (Redis)"
//	@Router			/me/notifications [get]
func (h *NotificationHandler) List(c *echo.Context) error {
	citizen, err := currentCitizen(c)
	if err != nil {
		return err
	}
	page, err := pagination.Parse(c)
	if err != nil {
		return err
	}
	unreadOnly, err := queryBool(c, "unread_only")
	if err != nil {
		return err
	}
	res, err := h.svc.List(c.Request().Context(), citizen.ID, unreadOnly != nil && *unreadOnly, page)
	if err != nil {
		return err
	}
	items := make([]dto.NotificationResponse, 0, len(res.Rows))
	for _, r := range res.Rows {
		items = append(items, notificationResponse(r))
	}
	list := pagination.NewList(items, page, res.Total)
	return c.JSON(http.StatusOK, dto.NotificationListResponse{Data: list.Data, Meta: list.Meta, UnreadCount: res.UnreadCount})
}

// MarkRead godoc
//
//	@Summary		Đánh dấu một thông báo đã đọc
//	@Description	Đã đọc rồi thì giữ thời điểm đọc cũ. Thông báo của người khác hoặc không có đều là 404.
//	@Tags			Citizen Notifications
//	@Security		BearerAuth
//	@Param			id	path	int	true	"ID thông báo"
//	@Success		204
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập, token không còn hiệu lực, hoặc token cán bộ"
//	@Failure		403	{object}	apperr.Response	"Tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu trước (password_change_required)"
//	@Failure		404	{object}	apperr.Response	"Không có thông báo này"
//	@Failure		503	{object}	apperr.Response	"Không kiểm tra được phiên đăng nhập (Redis)"
//	@Router			/me/notifications/{id}/read [patch]
func (h *NotificationHandler) MarkRead(c *echo.Context) error {
	citizen, err := currentCitizen(c)
	if err != nil {
		return err
	}
	id, err := pathID(c, "id", "Không có thông báo này")
	if err != nil {
		return err
	}
	if err := h.svc.MarkRead(c.Request().Context(), citizen.ID, id); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// MarkAllRead godoc
//
//	@Summary		Đánh dấu mọi thông báo đã đọc
//	@Tags			Citizen Notifications
//	@Security		BearerAuth
//	@Success		204
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập, token không còn hiệu lực, hoặc token cán bộ"
//	@Failure		403	{object}	apperr.Response	"Tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu trước (password_change_required)"
//	@Failure		503	{object}	apperr.Response	"Không kiểm tra được phiên đăng nhập (Redis)"
//	@Router			/me/notifications/read-all [patch]
func (h *NotificationHandler) MarkAllRead(c *echo.Context) error {
	citizen, err := currentCitizen(c)
	if err != nil {
		return err
	}
	if err := h.svc.MarkAllRead(c.Request().Context(), citizen.ID); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// Settings godoc
//
//	@Summary		Cài đặt nhận email thông báo
//	@Tags			Citizen Notifications
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	dto.NotificationSettingsResponse
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập, token không còn hiệu lực, hoặc token cán bộ"
//	@Failure		403	{object}	apperr.Response	"Tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu trước (password_change_required)"
//	@Failure		503	{object}	apperr.Response	"Không kiểm tra được phiên đăng nhập (Redis)"
//	@Router			/me/notification-settings [get]
func (h *NotificationHandler) Settings(c *echo.Context) error {
	citizen, err := currentCitizen(c)
	if err != nil {
		return err
	}
	enabled, err := h.svc.Settings(c.Request().Context(), citizen.ID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, dto.NotificationSettingsResponse{EmailEnabled: enabled})
}

// UpdateSettings godoc
//
//	@Summary		Bật / tắt email thông báo
//	@Description	Email gửi tới email tài khoản khi có thông báo mới (vd. hồ sơ được tiếp nhận). Thông báo trên trang vẫn có dù tắt email.
//	@Tags			Citizen Notifications
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dto.NotificationSettingsRequest	true	"email_enabled bắt buộc"
//	@Success		200		{object}	dto.NotificationSettingsResponse
//	@Failure		400		{object}	apperr.Response	"Body không phải JSON hợp lệ, hoặc email_enabled không phải true / false"
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập, token không còn hiệu lực, hoặc token cán bộ"
//	@Failure		403		{object}	apperr.Response	"Tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu trước (password_change_required)"
//	@Failure		422		{object}	apperr.Response	"Thiếu email_enabled (hoặc null)"
//	@Failure		503		{object}	apperr.Response	"Không kiểm tra được phiên đăng nhập (Redis)"
//	@Router			/me/notification-settings [put]
func (h *NotificationHandler) UpdateSettings(c *echo.Context) error {
	citizen, err := currentCitizen(c)
	if err != nil {
		return err
	}
	var req dto.NotificationSettingsRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	enabled, err := h.svc.UpdateSettings(c.Request().Context(), citizen, req.EmailEnabled)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, dto.NotificationSettingsResponse{EmailEnabled: enabled})
}
