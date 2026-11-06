package handlers

import (
	"net/http"
	"regexp"
	"strings"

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
//	@Param			Idempotency-Key	header		string	false	"UUID; gửi lại cùng key → trả hồ sơ đã tạo (201, header Idempotent-Replayed), kể cả khi payload khác"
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
//	@Header			201				{string}	Idempotent-Replayed	"true khi trả lại hồ sơ đã tạo trước đó với cùng Idempotency-Key"
//	@Failure		400				{object}	apperr.Response	"Body không phải multipart/form-data hợp lệ, hoặc Idempotency-Key không phải UUID"
//	@Failure		401				{object}	apperr.Response	"Chưa đăng nhập, token không còn hiệu lực, hoặc token cán bộ"
//	@Failure		403				{object}	apperr.Response	"Tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu trước (password_change_required)"
//	@Failure		404				{object}	apperr.Response	"Dịch vụ không có hoặc không nhận hồ sơ"
//	@Failure		409				{object}	apperr.Response	"Dịch vụ vừa được sửa sau lúc tải form (stale_update) hoặc vừa chuyển phòng ban (conflict), hoặc hồ sơ gửi bằng Idempotency-Key này đã bị xóa (conflict)"
//	@Failure		413				{object}	apperr.Response	"Tệp vượt MAX_UPLOAD_MB, form_data quá 1MB hoặc request quá lớn"
//	@Failure		422				{object}	apperr.Response	"Dữ liệu không hợp lệ: fields theo key trường của form, form_data, service_type_id hoặc file_N"
//	@Failure		429				{object}	apperr.Response	"Đang có một request upload khác hoặc quá 10 lần trong 10 phút"
//	@Header			429				{integer}	Retry-After	"Số giây chờ trước khi thử lại"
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
	key, err := idempotencyKey(c.Request())
	if err != nil {
		return err
	}
	// Có key thì tìm trước khi đọc body: gửi lại một hồ sơ đã tạo không phải đọc lại cả form và tệp.
	if key != "" {
		replay, err := h.svc.Replay(c.Request().Context(), citizen.ID, key)
		if err != nil {
			return err
		}
		if replay != nil {
			return respondSubmitted(c, replay)
		}
	}
	form, err := parseSubmitForm(c.Request())
	if err != nil {
		return err
	}
	defer form.close()

	result, err := h.svc.Submit(c.Request().Context(), citizen, form.serviceID, form.formData, form.serviceVersion, key, form.parts)
	if err != nil {
		return err
	}
	return respondSubmitted(c, result)
}

// respondSubmitted trả 201; hồ sơ tạo từ lần gửi trước (cùng Idempotency-Key) kèm header Idempotent-Replayed: true.
func respondSubmitted(c *echo.Context, result *services.SubmitResult) error {
	if result.Replayed {
		c.Response().Header().Set("Idempotent-Replayed", "true")
	}
	return c.JSON(http.StatusCreated, dto.SubmitApplicationResponse{ID: result.ID, Code: result.Code,
		Status: string(result.Status), StatusName: result.StatusName, SubmittedAt: result.SubmittedAt})
}

// idempotencyKey đọc header Idempotency-Key (tùy chọn): có gửi mà không phải UUID thì 400. Trả key chuẩn hóa chữ thường.
func idempotencyKey(r *http.Request) (string, error) {
	raw := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if raw == "" {
		return "", nil
	}
	if !uuidPattern.MatchString(raw) {
		return "", apperr.BadRequest("Idempotency-Key phải là UUID")
	}
	return strings.ToLower(raw), nil
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
