package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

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

// writeCatalog trả JSON kèm X-Cache: HIT khi lấy từ cache Redis, MISS khi đọc DB (để quan sát / test cache).
func writeCatalog(c *echo.Context, body any, hit bool) error {
	status := "MISS"
	if hit {
		status = "HIT"
	}
	c.Response().Header().Set("X-Cache", status)
	return c.JSON(http.StatusOK, body)
}

// Categories godoc
//
//	@Summary		Nhóm dịch vụ công
//	@Description	Công khai. Chỉ nhóm có ít nhất một dịch vụ đang nhận hồ sơ, xếp theo thứ tự hiển thị rồi tên. Cache Redis 5 phút; admin sửa danh mục thì lần đọc sau lấy bản mới ngay.
//	@Tags			Service Catalog
//	@Produce		json
//	@Success		200	{object}	dto.PublicCategoryListResponse
//	@Header			200	{string}	X-Cache	"HIT (từ cache) hoặc MISS (đọc DB)"
//	@Router			/service-categories [get]
func (h *ServiceCatalogHandler) Categories(c *echo.Context) error {
	res, hit, err := h.svc.Categories(c.Request().Context())
	if err != nil {
		return err
	}
	return writeCatalog(c, res, hit)
}

// List godoc
//
//	@Summary		Danh sách dịch vụ công
//	@Description	Công khai. Chỉ dịch vụ đang nhận hồ sơ, xếp theo tên. q tìm theo tên hoặc mã, không phân biệt hoa thường và không cần gõ dấu ("dang ky" khớp "Đăng ký"). Cache Redis 5 phút khi không có q, page ≤ 10, size là 20 hoặc 100 và trang có dữ liệu; tham số khác luôn đọc DB.
//	@Tags			Service Catalog
//	@Produce		json
//	@Param			page		query		int		false	"Trang, mặc định 1"
//	@Param			size		query		int		false	"Số dòng mỗi trang, mặc định 20, tối đa 100"
//	@Param			q			query		string	false	"Tên hoặc mã chứa chuỗi này"
//	@Param			category_id	query		int		false	"Lọc theo nhóm dịch vụ"
//	@Success		200			{object}	dto.PublicServiceListResponse
//	@Header			200			{string}	X-Cache	"HIT (từ cache) hoặc MISS (đọc DB)"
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
	res, hit, err := h.svc.List(c.Request().Context(), c.QueryParam("q"), categoryID, page)
	if err != nil {
		return err
	}
	return writeCatalog(c, res, hit)
}

// Get godoc
//
//	@Summary		Chi tiết dịch vụ công
//	@Description	Công khai. Mô tả, ghi chú hồ sơ, thời hạn xử lý, lệ phí, cơ quan tiếp nhận và các trường cần khai (chỉ trường đang bật; giấy tờ cần nộp là các trường type file). Dịch vụ đang tắt hoặc đã xóa trả 404. Cache Redis 60 giây; admin sửa dịch vụ / nhóm / phòng ban thì lần đọc sau lấy bản mới ngay.
//	@Tags			Service Catalog
//	@Produce		json
//	@Param			id	path		int	true	"ID dịch vụ"
//	@Success		200	{object}	dto.PublicServiceDetail
//	@Header			200	{string}	X-Cache	"HIT (từ cache) hoặc MISS (đọc DB)"
//	@Failure		404	{object}	apperr.Response	"Không có dịch vụ hoặc dịch vụ đang tắt"
//	@Router			/services/{id} [get]
func (h *ServiceCatalogHandler) Get(c *echo.Context) error {
	id, err := pathID(c, "id", msgServiceNotFound)
	if err != nil {
		return err
	}
	res, hit, err := h.svc.Get(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return writeCatalog(c, res, hit)
}
