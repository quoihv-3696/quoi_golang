package handlers

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// MyApplicationHandler là API công dân xem hồ sơ của mình, tải tài liệu và nộp bổ sung.
type MyApplicationHandler struct {
	svc *services.MyApplicationService
}

func NewMyApplicationHandler(svc *services.MyApplicationService) *MyApplicationHandler {
	return &MyApplicationHandler{svc: svc}
}

// List godoc
//
//	@Summary		Hồ sơ của công dân
//	@Description	Mới nộp trước. Trạng thái thay đổi khi cán bộ xử lý: client tự tải lại định kỳ (vd. 30 giây) để theo dõi.
//	@Tags			Citizen Applications
//	@Produce		json
//	@Security		BearerAuth
//	@Param			page	query		int		false	"Trang, mặc định 1"
//	@Param			size	query		int		false	"Số dòng mỗi trang, mặc định 20, tối đa 100"
//	@Param			status	query		string	false	"Lọc theo trạng thái"	Enums(received, processing, supplement_required, approved, rejected)
//	@Success		200		{object}	dto.MyApplicationListResponse
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập, token không còn hiệu lực, hoặc token cán bộ"
//	@Failure		403		{object}	apperr.Response	"Tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu trước (password_change_required)"
//	@Failure		422		{object}	apperr.Response	"Tham số lọc / phân trang không hợp lệ"
//	@Failure		503		{object}	apperr.Response	"Không kiểm tra được phiên đăng nhập (Redis)"
//	@Router			/me/applications [get]
func (h *MyApplicationHandler) List(c *echo.Context) error {
	citizen, err := currentCitizen(c)
	if err != nil {
		return err
	}
	page, err := pagination.Parse(c)
	if err != nil {
		return err
	}
	rows, total, err := h.svc.List(c.Request().Context(), citizen.ID, c.QueryParam("status"), page)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, dto.MyApplicationListResponse{Data: dto.NewRecentApplicationResponses(rows),
		Meta: pagination.Meta{Page: page.Page, Size: page.Size, Total: total}})
}

// Get godoc
//
//	@Summary		Chi tiết hồ sơ của công dân
//	@Description	Thông tin dịch vụ, dữ liệu đã khai (nhãn theo bản chụp form lúc nộp), tài liệu, dòng thời gian (cũ trước; không có tên cán bộ và tin nhắn nội bộ), kết quả và thao tác công dân làm được. Hồ sơ của người khác hoặc không có đều là 404. Client tự tải lại định kỳ để theo dõi tiến trình.
//	@Tags			Citizen Applications
//	@Produce		json
//	@Security		BearerAuth
//	@Param			code	path		string	true	"Mã hồ sơ, vd. HS-20261102-000042"
//	@Success		200		{object}	dto.MyApplicationDetailResponse
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập, token không còn hiệu lực, hoặc token cán bộ"
//	@Failure		403		{object}	apperr.Response	"Tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu trước (password_change_required)"
//	@Failure		404		{object}	apperr.Response	"Không có hồ sơ này"
//	@Failure		503		{object}	apperr.Response	"Không kiểm tra được phiên đăng nhập (Redis)"
//	@Router			/me/applications/{code} [get]
func (h *MyApplicationHandler) Get(c *echo.Context) error {
	citizen, err := currentCitizen(c)
	if err != nil {
		return err
	}
	detail, err := h.svc.Get(c.Request().Context(), citizen.ID, c.Param("code"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, detail)
}

// Document godoc
//
//	@Summary		Tải một tài liệu của hồ sơ
//	@Description	Trả nội dung tệp (Content-Disposition: attachment, tên gốc). Tài liệu không thuộc hồ sơ của công dân này đều là 404. Response có Cache-Control: private, no-store.
//	@Tags			Citizen Applications
//	@Produce		application/octet-stream
//	@Security		BearerAuth
//	@Param			code	path		string	true	"Mã hồ sơ"
//	@Param			docId	path		int		true	"ID tài liệu"
//	@Success		200		{file}		file
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập, token không còn hiệu lực, hoặc token cán bộ"
//	@Failure		403		{object}	apperr.Response	"Tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu trước (password_change_required)"
//	@Failure		404		{object}	apperr.Response	"Không có hồ sơ / tài liệu này"
//	@Failure		503		{object}	apperr.Response	"Không kiểm tra được phiên đăng nhập (Redis)"
//	@Router			/me/applications/{code}/documents/{docId} [get]
func (h *MyApplicationHandler) Document(c *echo.Context) error {
	citizen, err := currentCitizen(c)
	if err != nil {
		return err
	}
	docID, err := pathID(c, "docId", "Không có hồ sơ hoặc tài liệu này")
	if err != nil {
		return err
	}
	file, err := h.svc.Document(c.Request().Context(), citizen.ID, c.Param("code"), docID)
	if err != nil {
		return err
	}
	defer func() { _ = file.Body.Close() }()

	// Tệp do công dân tải lên nên không bao giờ để trình duyệt tự hiển thị / đoán kiểu: luôn tải về, nosniff.
	header := c.Response().Header()
	header.Set("Content-Disposition", attachmentDisposition(file.Document.FileName))
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Cache-Control", "private, no-store")
	if file.Document.SizeBytes > 0 {
		header.Set("Content-Length", strconv.FormatInt(file.Document.SizeBytes, 10))
	}
	return c.Stream(http.StatusOK, file.Document.MimeType, file.Body)
}

// Supplement godoc
//
//	@Summary		Công dân nộp bổ sung hồ sơ
//	@Description	Chỉ khi hồ sơ đang "Yêu cầu bổ sung": thêm tài liệu bổ sung, hồ sơ chuyển "Đang xử lý" (cán bộ đang giữ không đổi). Cần ít nhất 1 tệp, tối đa 10 tệp, mỗi tệp ≤ MAX_UPLOAD_MB, chỉ pdf / jpg / png (kiểm theo nội dung). note tùy chọn, tối đa 2000 ký tự. Trả chi tiết hồ sơ mới.
//	@Tags			Citizen Applications
//	@Accept			multipart/form-data
//	@Produce		json
//	@Security		BearerAuth
//	@Param			code	path		string	true	"Mã hồ sơ"
//	@Param			note	formData	string	false	"Ghi chú gửi cán bộ"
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
//	@Success		200		{object}	dto.MyApplicationDetailResponse
//	@Failure		400		{object}	apperr.Response	"Body không phải multipart/form-data hợp lệ (chỉ báo khi hồ sơ của mình đang yêu cầu bổ sung; hồ sơ khác / sai trạng thái trả 404 / 409 trước khi đọc body)"
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập, token không còn hiệu lực, hoặc token cán bộ"
//	@Failure		403		{object}	apperr.Response	"Tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu trước (password_change_required)"
//	@Failure		404		{object}	apperr.Response	"Không có hồ sơ này"
//	@Failure		409		{object}	apperr.Response	"Hồ sơ không ở trạng thái yêu cầu bổ sung"
//	@Failure		413		{object}	apperr.Response	"Tệp vượt MAX_UPLOAD_MB hoặc request quá lớn"
//	@Failure		429		{object}	apperr.Response	"Đang có một request upload khác hoặc quá 10 lần trong 10 phút"
//	@Header			429		{integer}	Retry-After	"Số giây chờ trước khi thử lại"
//	@Failure		422		{object}	apperr.Response	"Thiếu tệp, tệp sai loại, ô tệp không hợp lệ (files / file_N) hoặc ghi chú quá dài (note)"
//	@Failure		503		{object}	apperr.Response	"Không kiểm tra được phiên đăng nhập (Redis)"
//	@Router			/me/applications/{code}/supplements [post]
func (h *MyApplicationHandler) Supplement(c *echo.Context) error {
	citizen, err := currentCitizen(c)
	if err != nil {
		return err
	}
	// Kiểm chủ hồ sơ và trạng thái trước khi đọc body: mã của người khác không làm server đệm cả multipart.
	app, err := h.svc.CheckSupplement(c.Request().Context(), citizen.ID, c.Param("code"))
	if err != nil {
		return err
	}
	form, err := parseSupplementForm(c.Request())
	if err != nil {
		return err
	}
	defer form.close()
	detail, err := h.svc.Supplement(c.Request().Context(), citizen.ID, app, form.note, form.parts)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, detail)
}
