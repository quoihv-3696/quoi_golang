package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// ServiceCatalogHandler là danh mục dịch vụ công khai (không cần đăng nhập).
type ServiceCatalogHandler struct {
	svc *services.ServiceCatalogService
}

func NewServiceCatalogHandler(svc *services.ServiceCatalogService) *ServiceCatalogHandler {
	return &ServiceCatalogHandler{svc: svc}
}

// Categories godoc
//
//	@Summary		Nhóm dịch vụ công
//	@Description	Công khai. Chỉ nhóm có ít nhất một dịch vụ đang nhận hồ sơ, xếp theo thứ tự hiển thị rồi tên.
//	@Tags			Service Catalog
//	@Produce		json
//	@Success		200	{object}	dto.PublicCategoryListResponse
//	@Router			/service-categories [get]
func (h *ServiceCatalogHandler) Categories(c *echo.Context) error {
	rows, err := h.svc.Categories(c.Request().Context())
	if err != nil {
		return err
	}
	items := make([]dto.PublicCategoryResponse, len(rows))
	for i, row := range rows {
		items[i] = dto.NewPublicCategoryResponse(row)
	}
	return c.JSON(http.StatusOK, dto.PublicCategoryListResponse{Data: items})
}

// List godoc
//
//	@Summary		Danh sách dịch vụ công
//	@Description	Công khai. Chỉ dịch vụ đang nhận hồ sơ, xếp theo tên. q tìm theo tên hoặc mã, không phân biệt hoa thường và không cần gõ dấu ("dang ky" khớp "Đăng ký").
//	@Tags			Service Catalog
//	@Produce		json
//	@Param			page		query		int		false	"Trang, mặc định 1"
//	@Param			size		query		int		false	"Số dòng mỗi trang, mặc định 20, tối đa 100"
//	@Param			q			query		string	false	"Tên hoặc mã chứa chuỗi này"
//	@Param			category_id	query		int		false	"Lọc theo nhóm dịch vụ"
//	@Success		200			{object}	dto.PublicServiceListResponse
//	@Failure		422			{object}	apperr.Response	"Tham số lọc / phân trang không hợp lệ"
//	@Router			/services [get]
func (h *ServiceCatalogHandler) List(c *echo.Context) error {
	page, err := pagination.Parse(c)
	if err != nil {
		return err
	}
	categoryID, err := queryID(c, "category_id")
	if err != nil {
		return err
	}
	rows, total, err := h.svc.List(c.Request().Context(), c.QueryParam("q"), categoryID, page)
	if err != nil {
		return err
	}
	items := make([]dto.PublicServiceSummary, len(rows))
	for i, row := range rows {
		items[i] = dto.NewPublicServiceSummary(row)
	}
	return c.JSON(http.StatusOK, dto.PublicServiceListResponse(pagination.NewList(items, page, total)))
}

// Get godoc
//
//	@Summary		Chi tiết dịch vụ công
//	@Description	Công khai. Mô tả, ghi chú hồ sơ, thời hạn xử lý, lệ phí, cơ quan tiếp nhận và các trường cần khai (chỉ trường đang bật; giấy tờ cần nộp là các trường type file). Dịch vụ đang tắt hoặc đã xóa trả 404.
//	@Tags			Service Catalog
//	@Produce		json
//	@Param			id	path		int	true	"ID dịch vụ"
//	@Success		200	{object}	dto.PublicServiceDetail
//	@Failure		404	{object}	apperr.Response	"Không có dịch vụ hoặc dịch vụ đang tắt"
//	@Router			/services/{id} [get]
func (h *ServiceCatalogHandler) Get(c *echo.Context) error {
	id, err := pathID(c, "id", msgServiceNotFound)
	if err != nil {
		return err
	}
	row, err := h.svc.Get(c.Request().Context(), id)
	if err != nil {
		return err
	}
	res, err := dto.NewPublicServiceDetail(*row)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, res)
}
