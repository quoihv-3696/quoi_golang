package handlers

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/csvio"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// AdminImportHandler nhập CSV (chỉ super admin): tải template và import công dân / cán bộ / phòng ban / dịch vụ.
// Import tất cả hoặc không gì cả: một dòng lỗi thì không tạo bản ghi nào.
type AdminImportHandler struct {
	svc *services.ImportService
}

func NewAdminImportHandler(svc *services.ImportService) *AdminImportHandler {
	return &AdminImportHandler{svc: svc}
}

const (
	msgImportEntityNotFound = "Không có loại dữ liệu này"
	// importFormMemory là phần multipart giữ trong RAM: vừa đủ một file import tối đa, tệp lớn hơn ghi ra thư mục tạm.
	importFormMemory = dto.MaxImportBytes + 1<<20
)

// importEntity lấy :entity từ đường dẫn; tên lạ là 404.
func importEntity(c *echo.Context) (string, error) {
	entity := c.Param("entity")
	if !dto.IsImportEntity(entity) {
		return "", apperr.NotFound(msgImportEntityNotFound)
	}
	return entity, nil
}

// Template godoc
//
//	@Summary		Tải template CSV để import
//	@Description	Chỉ super admin. Trả tệp CSV UTF-8 có BOM chỉ gồm dòng header của loại dữ liệu. Tên tệp <entity>-template.csv.
//	@Tags			Admin Import Export
//	@Produce		text/csv,json
//	@Security		BearerAuth
//	@Param			entity	path		string	true	"Loại dữ liệu"	Enums(citizens, staff, departments, service-types)
//	@Success		200		{string}	string	"Tệp CSV"
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		404		{object}	apperr.Response	"Loại dữ liệu không tồn tại"
//	@Router			/admin/import/{entity}/template [get]
func (h *AdminImportHandler) Template(c *echo.Context) error {
	entity, err := importEntity(c)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	buf.WriteString(csvio.BOM)
	w := csv.NewWriter(&buf)
	if err := w.Write(services.ImportColumns(entity)); err != nil {
		return err
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return err
	}
	c.Response().Header().Set("Content-Disposition", attachmentDisposition(entity+"-template.csv"))
	return c.Blob(http.StatusOK, "text/csv; charset=utf-8", buf.Bytes())
}

// Import godoc
//
//	@Summary		Import CSV
//	@Description	Chỉ super admin. Nhận multipart/form-data với ô file (.csv UTF-8, tối đa 5 MB, tối đa 5000 dòng dữ liệu; dấu phân cách , hoặc ; nhận theo dòng header). Kiểm tra toàn bộ file rồi tạo trong một giao dịch: có lỗi thì không tạo gì. Lỗi từng dòng trả 422 mã import_invalid kèm error.rows (tối đa 100 dòng lỗi đầu); lỗi cả file (sai định dạng, thiếu cột, rỗng, quá số dòng) là 422 validation_failed với fields.file. Tài khoản tạo mới dùng mật khẩu mặc định và bị buộc đổi ở lần đăng nhập đầu.
//	@Tags			Admin Import Export
//	@Accept			multipart/form-data
//	@Produce		json
//	@Security		BearerAuth
//	@Param			entity	path		string	true	"Loại dữ liệu"	Enums(citizens, staff, departments, service-types)
//	@Param			file	formData	file	true	"Tệp CSV"
//	@Success		200		{object}	dto.ImportResultResponse
//	@Failure		401		{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403		{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		404		{object}	apperr.Response	"Loại dữ liệu không tồn tại"
//	@Failure		409		{object}	apperr.Response	"Dữ liệu trùng với bản ghi đã có (tranh chấp lúc ghi)"
//	@Failure		413		{object}	apperr.Response	"Tệp quá lớn"
//	@Failure		422		{object}	apperr.Response	"Tệp sai định dạng (fields.file) hoặc có dòng lỗi (import_invalid, kèm rows)"
//	@Failure		503		{object}	apperr.Response	"Chưa cấu hình mật khẩu mặc định đủ mạnh, hoặc giao dịch quá hạn"
//	@Router			/admin/import/{entity} [post]
func (h *AdminImportHandler) Import(c *echo.Context) error {
	entity, err := importEntity(c)
	if err != nil {
		return err
	}
	r := c.Request()
	if err := r.ParseMultipartForm(importFormMemory); err != nil {
		return multipartError(err)
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	headers := r.MultipartForm.File["file"]
	if len(headers) == 0 {
		return apperr.Invalid("file", "Chọn tệp CSV để import")
	}
	if headers[0].Size > dto.MaxImportBytes {
		return apperr.TooLarge(fmt.Sprintf("Tệp tối đa %dMB", dto.MaxImportBytes>>20))
	}
	file, err := headers[0].Open()
	if err != nil {
		return fmt.Errorf("mở tệp import: %w", err)
	}
	defer func() { _ = file.Close() }()
	n, err := h.svc.Import(r.Context(), entity, file)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, dto.ImportResultResponse{Imported: n})
}
