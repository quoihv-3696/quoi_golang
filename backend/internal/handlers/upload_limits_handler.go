package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
)

// UploadLimitsHandler công bố giới hạn tệp đính kèm để client không phải ghi cứng.
type UploadLimitsHandler struct {
	maxFileBytes int64
}

func NewUploadLimitsHandler(maxFileBytes int64) *UploadLimitsHandler {
	return &UploadLimitsHandler{maxFileBytes: maxFileBytes}
}

// Get godoc
//
//	@Summary		Giới hạn tệp đính kèm
//	@Description	Dung lượng tối đa một tệp (MAX_UPLOAD_MB), số tệp tối đa mỗi lần nộp và các MIME type được nhận. Công khai, không cần đăng nhập.
//	@Tags			System
//	@Produce		json
//	@Success		200	{object}	dto.UploadLimitsResponse
//	@Router			/upload-limits [get]
func (h *UploadLimitsHandler) Get(c *echo.Context) error {
	return c.JSON(http.StatusOK, dto.UploadLimitsResponse{
		MaxFileBytes: h.maxFileBytes,
		MaxFiles:     dto.MaxApplicationFiles,
		AllowedTypes: storage.AllowedTypes(),
	})
}
