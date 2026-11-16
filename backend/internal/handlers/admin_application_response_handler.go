package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
)

// ForwardRecipients godoc
//
//	@Summary		Cán bộ nhận được hồ sơ chuyển tới
//	@Description	Staff / manager đang hoạt động, đã thuộc phòng ban, trừ chính người gọi; theo tên phòng, manager trước, rồi họ tên; không phân trang. Chỉ có họ tên, vai trò, phòng. Mọi role cán bộ dùng được (cho dialog chuyển hồ sơ).
//	@Tags			Admin Applications
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	dto.ForwardRecipientListResponse
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Router			/admin/applications/forward-recipients [get]
func (h *AdminApplicationWorkflowHandler) ForwardRecipients(c *echo.Context) error {
	staff, err := currentStaff(c)
	if err != nil {
		return err
	}
	items, err := h.svc.ForwardRecipients(c.Request().Context(), staff)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, dto.ForwardRecipientListResponse{Data: items})
}

// UploadResponse godoc
//
//	@Summary		Tải tài liệu phản hồi cho công dân
//	@Description	Chỉ người đang giữ, và chỉ trước khi quyết định: hồ sơ "Đã tiếp nhận" / "Đang xử lý" / "Yêu cầu bổ sung" (đã duyệt / từ chối thì 409, vì hồ sơ tự trả kết quả sau quyết định). Cần ít nhất 1 tệp, tối đa 10 tệp, mỗi tệp ≤ MAX_UPLOAD_MB, chỉ pdf / jpg / png (kiểm theo nội dung). note tùy chọn, tối đa 2000 ký tự, công dân thấy. Công dân xem và tải được ngay. Trả chi tiết hồ sơ mới.
//	@Tags			Admin Applications
//	@Accept			multipart/form-data
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		int		true	"ID hồ sơ"
//	@Param			note	formData	string	false	"Ghi chú gửi công dân"
//	@Param			file_1	formData	file	false	"Tệp 1"
//	@Param			file_2	formData	file	false	"Tệp 2"
//	@Param			file_3	formData	file	false	"Tệp 3"
//	@Param			file_4	formData	file	false	"Tệp 4"
//	@Param			file_5	formData	file	false	"Tệp 5"
//	@Param			file_6	formData	file	false	"Tệp 6"
//	@Param			file_7	formData	file	false	"Tệp 7"
//	@Param			file_8	formData	file	false	"Tệp 8"
//	@Param			file_9	formData	file	false	"Tệp 9"
//	@Param			file_10	formData	file	false	"Tệp 10"
//	@Success		200		{object}	dto.AdminApplicationDetailResponse
//	@Failure		400		{object}	apperr.Response	"Body không phải multipart/form-data hợp lệ (chỉ báo khi được tải; ngoài phạm vi / sai người / hồ sơ đã đóng trả 404 / 403 / 409 trước khi đọc body)"
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Không phải người đang giữ, tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		404		{object}	apperr.Response	"Không có hồ sơ này trong phạm vi của bạn"
//	@Failure		409		{object}	apperr.Response	"Hồ sơ đã trả kết quả hoặc vừa được người khác cập nhật"
//	@Failure		413		{object}	apperr.Response	"Tệp vượt MAX_UPLOAD_MB hoặc request quá lớn"
//	@Failure		422		{object}	apperr.Response	"Thiếu tệp, tệp sai loại, ô tệp không hợp lệ (files / file_N) hoặc ghi chú quá dài (note)"
//	@Failure		503		{object}	apperr.Response	"Chưa cấu hình nơi lưu tệp hoặc hệ thống đang bận"
//	@Router			/admin/applications/{id}/documents [post]
func (h *AdminApplicationWorkflowHandler) UploadResponse(c *echo.Context) error {
	staff, id, err := staffAndID(c)
	if err != nil {
		return err
	}
	// Kiểm phạm vi, người và trạng thái trước khi đọc body: hồ sơ không được tải thì server không đệm cả multipart.
	if err := h.svc.CheckUploadResponse(c.Request().Context(), staff, id); err != nil {
		return err
	}
	form, err := parseSupplementForm(c.Request())
	if err != nil {
		return err
	}
	defer form.close()
	return detailOrError(c)(h.svc.UploadResponse(c.Request().Context(), staff, id, form.note, form.parts))
}
