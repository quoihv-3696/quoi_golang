package handlers

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// AdminApplicationHandler là API cán bộ xem hồ sơ theo phạm vi của mình (danh sách, chi tiết, tài liệu, badge hồ sơ
// mới) và super admin xóa mềm hồ sơ đã trả kết quả.
type AdminApplicationHandler struct {
	svc *services.AdminApplicationService
}

func NewAdminApplicationHandler(svc *services.AdminApplicationService) *AdminApplicationHandler {
	return &AdminApplicationHandler{svc: svc}
}

const msgAdminAppNotFound = "Không có hồ sơ này"

// List godoc
//
//	@Summary		Danh sách hồ sơ theo phạm vi cán bộ
//	@Description	Phạm vi: super admin mọi hồ sơ; manager hồ sơ của phòng mình, hồ sơ đang ở cán bộ phòng mình và hồ sơ mình đang giữ / từng xử lý; staff hồ sơ mình đang giữ / từng xử lý. tab=holding: tôi đang giữ, chưa trả kết quả (kèm received_at, mới nhận trước); tab=handled: tôi từng thao tác, nay không còn giữ hoặc đã trả kết quả (kèm my_last_action); tab=all: toàn bộ phạm vi, chỉ manager / super admin. Mặc định: super admin all, còn lại holding. from / to là ngày nộp theo giờ Việt Nam. Client tự tải lại định kỳ.
//	@Tags			Admin Applications
//	@Produce		json
//	@Security		BearerAuth
//	@Param			tab				query		string	false	"Tab"	Enums(holding, handled, all)
//	@Param			page			query		int		false	"Trang, mặc định 1"
//	@Param			size			query		int		false	"Số dòng mỗi trang, mặc định 20, tối đa 100"
//	@Param			status			query		string	false	"Lọc theo trạng thái"	Enums(received, processing, supplement_required, approved, rejected)
//	@Param			service_type_id	query		int		false	"Lọc theo dịch vụ"
//	@Param			citizen_q		query		string	false	"Họ tên (không dấu) / email / CCCD người nộp chứa chuỗi này"
//	@Param			assignee_id		query		int		false	"Lọc theo người đang giữ"
//	@Param			from			query		string	false	"Nộp từ ngày (YYYY-MM-DD)"
//	@Param			to				query		string	false	"Nộp đến hết ngày (YYYY-MM-DD)"
//	@Success		200				{object}	dto.AdminApplicationListResponse
//	@Failure		401				{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403				{object}	apperr.Response	"Tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		422				{object}	apperr.Response	"Tham số lọc / phân trang / tab không hợp lệ (staff không có tab all)"
//	@Router			/admin/applications [get]
func (h *AdminApplicationHandler) List(c *echo.Context) error {
	staff, err := currentStaff(c)
	if err != nil {
		return err
	}
	page, err := pagination.Parse(c)
	if err != nil {
		return err
	}
	serviceID, err := queryID(c, "service_type_id")
	if err != nil {
		return err
	}
	assigneeID, err := queryID(c, "assignee_id")
	if err != nil {
		return err
	}
	q := services.AdminApplicationQuery{Tab: c.QueryParam("tab"), Status: c.QueryParam("status"), CitizenQ: c.QueryParam("citizen_q"),
		From: c.QueryParam("from"), To: c.QueryParam("to"), ServiceTypeID: serviceID, AssigneeID: assigneeID}
	items, total, err := h.svc.List(c.Request().Context(), staff, q, page)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, dto.AdminApplicationListResponse{Data: items,
		Meta: pagination.Meta{Page: page.Page, Size: page.Size, Total: total}})
}

// UnseenCount godoc
//
//	@Summary		Số hồ sơ mới chưa xem
//	@Description	Hồ sơ tôi đang giữ, chưa mở xem, chưa trả kết quả. Dùng cho badge "Hồ sơ" (client tải lại định kỳ).
//	@Tags			Admin Applications
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	dto.UnseenCountResponse
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Router			/admin/applications/unseen-count [get]
func (h *AdminApplicationHandler) UnseenCount(c *echo.Context) error {
	staff, err := currentStaff(c)
	if err != nil {
		return err
	}
	n, err := h.svc.UnseenCount(c.Request().Context(), staff)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, dto.UnseenCountResponse{Count: n})
}

// ServiceOptions godoc
//
//	@Summary		Dịch vụ cho bộ lọc danh sách hồ sơ
//	@Description	Mọi dịch vụ (kể cả đang tắt, đã xóa: deleted = true), chưa xóa trước rồi theo tên, không phân trang. Mọi role cán bộ dùng được.
//	@Tags			Admin Applications
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	dto.AdminServiceOptionListResponse
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Router			/admin/applications/service-options [get]
func (h *AdminApplicationHandler) ServiceOptions(c *echo.Context) error {
	items, err := h.svc.ServiceOptions(c.Request().Context())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, dto.AdminServiceOptionListResponse{Data: items})
}

// Get godoc
//
//	@Summary		Chi tiết hồ sơ phía cán bộ
//	@Description	Người nộp, dữ liệu đã khai (bản chụp form), tài liệu, dòng thời gian đầy đủ (người thao tác, người nhận, ghi chú), allowed_actions của cán bộ đang xem (rỗng = chỉ xem). Ngoài phạm vi hoặc không có → 404.
//	@Tags			Admin Applications
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		int	true	"ID hồ sơ"
//	@Success		200	{object}	dto.AdminApplicationDetailResponse
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		404	{object}	apperr.Response	"Không có hồ sơ này trong phạm vi của bạn"
//	@Router			/admin/applications/{id} [get]
func (h *AdminApplicationHandler) Get(c *echo.Context) error {
	staff, id, err := staffAndID(c)
	if err != nil {
		return err
	}
	detail, err := h.svc.Get(c.Request().Context(), staff, id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, detail)
}

// Document godoc
//
//	@Summary		Tải một tài liệu của hồ sơ (cán bộ)
//	@Description	Như phía công dân (attachment, tên gốc UTF-8, nosniff); hồ sơ ngoài phạm vi / tài liệu không thuộc hồ sơ → 404. Response có Cache-Control: private, no-store.
//	@Tags			Admin Applications
//	@Produce		application/octet-stream
//	@Security		BearerAuth
//	@Param			id		path		int	true	"ID hồ sơ"
//	@Param			docId	path		int	true	"ID tài liệu"
//	@Success		200		{file}		file
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Tài khoản bị khóa (account_locked) hoặc phải đổi mật khẩu"
//	@Failure		404		{object}	apperr.Response	"Không có hồ sơ / tài liệu này trong phạm vi của bạn"
//	@Router			/admin/applications/{id}/documents/{docId} [get]
func (h *AdminApplicationHandler) Document(c *echo.Context) error {
	staff, id, err := staffAndID(c)
	if err != nil {
		return err
	}
	docID, err := pathID(c, "docId", "Không có hồ sơ hoặc tài liệu này")
	if err != nil {
		return err
	}
	file, err := h.svc.Document(c.Request().Context(), staff, id, docID)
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

// staffAndID đọc cán bộ đang đăng nhập và :id của hồ sơ (id sai định dạng → 404).
func staffAndID(c *echo.Context) (*models.StaffAccount, uint, error) {
	staff, err := currentStaff(c)
	if err != nil {
		return nil, 0, err
	}
	id, err := pathID(c, "id", msgAdminAppNotFound)
	return staff, id, err
}
