package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// ApplicationSubmitHandler là API công dân nộp hồ sơ dịch vụ.
type ApplicationSubmitHandler struct {
	svc *services.ApplicationSubmitService
}

// NewApplicationSubmitHandler nhận svc nil khi server chưa cấu hình nơi lưu tệp: route trả 503 thay vì lỗi lúc chạy.
func NewApplicationSubmitHandler(svc *services.ApplicationSubmitService) *ApplicationSubmitHandler {
	return &ApplicationSubmitHandler{svc: svc}
}

// Submit godoc
//
//	@Summary		Công dân nộp hồ sơ dịch vụ
//	@Description	multipart/form-data. form_data là JSON các trường của dịch vụ (xem GET /services/{id}); trường loại file ghi tên ô tệp đã gửi: "file_1", hoặc mảng ["file_2","file_3"] khi trường cho nhiều tệp. Tối đa 10 tệp mỗi hồ sơ, mỗi tệp ≤ MAX_UPLOAD_MB (mặc định 10MB), chỉ pdf / jpg / png (kiểm theo nội dung tệp). Checkbox bắt buộc phải là true. Ví dụ form_data: {"household_head":"Nguyễn Văn An","ct01_form":"file_1","residence_proof":["file_2","file_3"]}. Hồ sơ được tự giao cho cán bộ phụ trách ít việc nhất (không có thì trưởng phòng); email xác nhận gửi tới email tài khoản nếu bật nhận email.
//	@Tags			Citizen Applications
//	@Accept			multipart/form-data
//	@Produce		json
//	@Security		BearerAuth
//	@Param			service_type_id	formData	int		true	"ID dịch vụ"
//	@Param			form_data		formData	string	true	"JSON dữ liệu form kèm ánh xạ trường file → ô tệp"
//	@Param			service_version	formData	string	false	"updated_at của dịch vụ lúc tải form (GET /services/{id}); khác bản đang lưu → 409 stale_update. Bỏ trống thì không kiểm"
//	@Param			file_1			formData	file	false	"Tệp 1"
//	@Param			file_2			formData	file	false	"Tệp 2"
//	@Param			file_3			formData	file	false	"Tệp 3"
//	@Param			file_4			formData	file	false	"Tệp 4"
//	@Param			file_5			formData	file	false	"Tệp 5"
//	@Param			file_6			formData	file	false	"Tệp 6"
//	@Param			file_7			formData	file	false	"Tệp 7"
//	@Param			file_8			formData	file	false	"Tệp 8"
//	@Param			file_9			formData	file	false	"Tệp 9"
//	@Param			file_10			formData	file	false	"Tệp 10"
//	@Success		201				{object}	dto.SubmitApplicationResponse
//	@Failure		400				{object}	apperr.Response	"Body không phải multipart/form-data hợp lệ"
//	@Failure		401				{object}	apperr.Response	"Chưa đăng nhập, token không còn hiệu lực, hoặc token cán bộ"
//	@Failure		403				{object}	apperr.Response	"Tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu trước (password_change_required)"
//	@Failure		404				{object}	apperr.Response	"Dịch vụ không có hoặc không nhận hồ sơ"
//	@Failure		409				{object}	apperr.Response	"Dịch vụ vừa được sửa sau lúc tải form (stale_update) hoặc vừa chuyển phòng ban (conflict)"
//	@Failure		413				{object}	apperr.Response	"Tệp vượt MAX_UPLOAD_MB, form_data quá 1MB hoặc request quá lớn"
//	@Failure		422				{object}	apperr.Response	"Dữ liệu không hợp lệ: fields theo key trường của form, form_data, service_type_id hoặc file_N"
//	@Failure		503				{object}	apperr.Response	"Không kiểm tra được phiên đăng nhập (Redis), hoặc hệ thống bận nên chưa ghi được hồ sơ"
//	@Router			/applications [post]
func (h *ApplicationSubmitHandler) Submit(c *echo.Context) error {
	citizen, ok := auth.CitizenFrom(c)
	if !ok {
		return apperr.Unauthorized("Chưa đăng nhập")
	}
	if h.svc == nil {
		return apperr.Unavailable("Chưa cấu hình nơi lưu tệp đính kèm")
	}
	form, err := parseSubmitForm(c.Request())
	if err != nil {
		return err
	}
	defer form.close()

	result, err := h.svc.Submit(c.Request().Context(), citizen, form.serviceID, form.formData, form.serviceVersion, form.parts)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, dto.SubmitApplicationResponse{ID: result.ID, Code: result.Code,
		Status: string(result.Status), StatusName: result.StatusName, SubmittedAt: result.SubmittedAt})
}
