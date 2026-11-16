package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// AdminApplicationWorkflowHandler là các thao tác xử lý hồ sơ của cán bộ: chuyển, yêu cầu bổ sung, từ chối, duyệt, trả
// kết quả, tải tài liệu phản hồi. Ai được làm gì ở trạng thái nào do internal/workflow quyết định; mỗi thao tác trả chi
// tiết hồ sơ mới.
type AdminApplicationWorkflowHandler struct {
	svc *services.ApplicationWorkflowService
}

func NewAdminApplicationWorkflowHandler(svc *services.ApplicationWorkflowService) *AdminApplicationWorkflowHandler {
	return &AdminApplicationWorkflowHandler{svc: svc}
}

// Forward godoc
//
//	@Summary		Chuyển hồ sơ cho cán bộ khác
//	@Description	Người đang giữ, manager của phòng hồ sơ, manager của phòng người đang giữ, super admin; hồ sơ chưa đóng. Người nhận: staff / manager đang hoạt động, đã thuộc phòng ban, khác người gửi và người đang giữ. Hồ sơ "Đã tiếp nhận" chuyển "Đang xử lý", trạng thái khác giữ nguyên; người nhận thấy hồ sơ là "mới". message là tin nhắn nội bộ, công dân không thấy.
//	@Tags			Admin Applications
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		int								true	"ID hồ sơ"
//	@Param			body	body		dto.ForwardApplicationRequest	true	"Người nhận và tin nhắn"
//	@Success		200		{object}	dto.AdminApplicationDetailResponse
//	@Failure		400		{object}	apperr.Response	"Body không phải JSON hợp lệ (kiểm trước mọi lỗi khác, kể cả 404 / 403 / 409)"
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Không được chuyển hồ sơ này, tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		404		{object}	apperr.Response	"Không có hồ sơ này trong phạm vi của bạn"
//	@Failure		409		{object}	apperr.Response	"Hồ sơ đã trả kết quả hoặc vừa được người khác cập nhật"
//	@Failure		422		{object}	apperr.Response	"Người nhận không hợp lệ (to_staff_account_id) hoặc tin nhắn quá dài (message)"
//	@Router			/admin/applications/{id}/forward [post]
func (h *AdminApplicationWorkflowHandler) Forward(c *echo.Context) error {
	staff, id, err := staffAndID(c)
	if err != nil {
		return err
	}
	var req dto.ForwardApplicationRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	return detailOrError(c)(h.svc.Forward(c.Request().Context(), staff, id, req))
}

// RequestSupplement godoc
//
//	@Summary		Yêu cầu công dân bổ sung hồ sơ
//	@Description	Chỉ người đang giữ, hồ sơ "Đã tiếp nhận" / "Đang xử lý". note bắt buộc (nội dung cần bổ sung, gửi công dân). Hồ sơ chuyển "Yêu cầu bổ sung"; công dân nhận thông báo và email (nếu bật).
//	@Tags			Admin Applications
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		int							true	"ID hồ sơ"
//	@Param			body	body		dto.ApplicationNoteRequest	true	"Nội dung cần bổ sung"
//	@Success		200		{object}	dto.AdminApplicationDetailResponse
//	@Failure		400		{object}	apperr.Response	"Body không phải JSON hợp lệ (kiểm trước mọi lỗi khác, kể cả 404 / 403 / 409)"
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Không phải người đang giữ, tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		404		{object}	apperr.Response	"Không có hồ sơ này trong phạm vi của bạn"
//	@Failure		409		{object}	apperr.Response	"Trạng thái hồ sơ không cho yêu cầu bổ sung, hồ sơ đã trả kết quả hoặc vừa được người khác cập nhật"
//	@Failure		422		{object}	apperr.Response	"Thiếu hoặc ghi chú quá dài (note)"
//	@Router			/admin/applications/{id}/request-supplement [post]
func (h *AdminApplicationWorkflowHandler) RequestSupplement(c *echo.Context) error {
	staff, id, err := staffAndID(c)
	if err != nil {
		return err
	}
	var req dto.ApplicationNoteRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	return detailOrError(c)(h.svc.RequestSupplement(c.Request().Context(), staff, id, req.Note))
}

// Reject godoc
//
//	@Summary		Từ chối hồ sơ
//	@Description	Người đang giữ (staff hoặc manager) hoặc super admin; hồ sơ "Đã tiếp nhận" / "Đang xử lý" / "Yêu cầu bổ sung". reason bắt buộc, gửi công dân. Hồ sơ chuyển "Bị từ chối"; công dân nhận thông báo và email (nếu bật). Email kết quả gửi xong thì hồ sơ tự được trả kết quả (returned_at, ghi vào dòng thời gian); công dân không nhận email thì trả ngay trong lần này.
//	@Tags			Admin Applications
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		int								true	"ID hồ sơ"
//	@Param			body	body		dto.RejectApplicationRequest	true	"Lý do từ chối"
//	@Success		200		{object}	dto.AdminApplicationDetailResponse
//	@Failure		400		{object}	apperr.Response	"Body không phải JSON hợp lệ (kiểm trước mọi lỗi khác, kể cả 404 / 403 / 409)"
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Không được từ chối hồ sơ này, tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		404		{object}	apperr.Response	"Không có hồ sơ này trong phạm vi của bạn"
//	@Failure		409		{object}	apperr.Response	"Trạng thái hồ sơ không cho từ chối, hồ sơ đã trả kết quả hoặc vừa được người khác cập nhật"
//	@Failure		422		{object}	apperr.Response	"Thiếu hoặc lý do quá dài (reason)"
//	@Router			/admin/applications/{id}/reject [post]
func (h *AdminApplicationWorkflowHandler) Reject(c *echo.Context) error {
	staff, id, err := staffAndID(c)
	if err != nil {
		return err
	}
	var req dto.RejectApplicationRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	return detailOrError(c)(h.svc.Reject(c.Request().Context(), staff, id, req.Reason))
}

// Approve godoc
//
//	@Summary		Duyệt hồ sơ
//	@Description	Manager đang giữ hoặc super admin (staff → 403); hồ sơ "Đã tiếp nhận" / "Đang xử lý". note tùy chọn, thành ghi chú kết quả gửi công dân. Hồ sơ chuyển "Đã duyệt"; công dân nhận thông báo và email (nếu bật). Email kết quả gửi xong thì hồ sơ tự được trả kết quả (returned_at, ghi vào dòng thời gian); công dân không nhận email thì trả ngay trong lần này.
//	@Tags			Admin Applications
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		int							true	"ID hồ sơ"
//	@Param			body	body		dto.ApplicationNoteRequest	false	"Ghi chú kết quả"
//	@Success		200		{object}	dto.AdminApplicationDetailResponse
//	@Failure		400		{object}	apperr.Response	"Body không phải JSON hợp lệ (kiểm trước mọi lỗi khác, kể cả 404 / 403 / 409)"
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Không được duyệt hồ sơ này, tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		404		{object}	apperr.Response	"Không có hồ sơ này trong phạm vi của bạn"
//	@Failure		409		{object}	apperr.Response	"Trạng thái hồ sơ không cho duyệt, hồ sơ đã trả kết quả hoặc vừa được người khác cập nhật"
//	@Failure		422		{object}	apperr.Response	"Ghi chú quá dài (note)"
//	@Router			/admin/applications/{id}/approve [post]
func (h *AdminApplicationWorkflowHandler) Approve(c *echo.Context) error {
	staff, id, err := staffAndID(c)
	if err != nil {
		return err
	}
	var req dto.ApplicationNoteRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	return detailOrError(c)(h.svc.Approve(c.Request().Context(), staff, id, req.Note))
}

// ReturnResult godoc
//
//	@Summary		Trả kết quả, đóng hồ sơ
//	@Description	Dự phòng khi hồ sơ chưa tự trả (email lỗi hoặc chưa gửi xong). Chỉ người đang giữ; hồ sơ "Đã duyệt" / "Bị từ chối" chưa trả (đã trả rồi thì 409). Ghi lúc trả kết quả, sau đó hồ sơ không còn thao tác nào. note tùy chọn, công dân thấy trên dòng thời gian. Không tạo thông báo mới.
//	@Tags			Admin Applications
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		int							true	"ID hồ sơ"
//	@Param			body	body		dto.ApplicationNoteRequest	false	"Ghi chú khi trả kết quả"
//	@Success		200		{object}	dto.AdminApplicationDetailResponse
//	@Failure		400		{object}	apperr.Response	"Body không phải JSON hợp lệ (kiểm trước mọi lỗi khác, kể cả 404 / 403 / 409)"
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Không phải người đang giữ, tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		404		{object}	apperr.Response	"Không có hồ sơ này trong phạm vi của bạn"
//	@Failure		409		{object}	apperr.Response	"Hồ sơ chưa có quyết định, đã trả kết quả hoặc vừa được người khác cập nhật"
//	@Failure		422		{object}	apperr.Response	"Ghi chú quá dài (note)"
//	@Router			/admin/applications/{id}/return-result [post]
func (h *AdminApplicationWorkflowHandler) ReturnResult(c *echo.Context) error {
	staff, id, err := staffAndID(c)
	if err != nil {
		return err
	}
	var req dto.ApplicationNoteRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	return detailOrError(c)(h.svc.ReturnResult(c.Request().Context(), staff, id, req.Note))
}

// detailOrError trả 200 + chi tiết hồ sơ mới, hoặc lỗi của service.
func detailOrError(c *echo.Context) func(*dto.AdminApplicationDetailResponse, error) error {
	return func(detail *dto.AdminApplicationDetailResponse, err error) error {
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, detail)
	}
}
