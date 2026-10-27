package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/docs"
)

// SwaggerUI trả trang Swagger UI; trang này đọc spec từ /docs/swagger.json.
func SwaggerUI(c *echo.Context) error {
	return c.HTMLBlob(http.StatusOK, docs.SwaggerUIPage)
}

// SwaggerSpec trả spec do swag sinh ra từ annotation trên handler (make swag).
func SwaggerSpec(c *echo.Context) error {
	return c.Blob(http.StatusOK, echo.MIMEApplicationJSON, []byte(docs.SwaggerInfo.ReadDoc()))
}
