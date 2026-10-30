package handlers

import (
	"strconv"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
)

// queryID đọc tham số lọc là id dương; rỗng = 0 (không lọc), sai định dạng → 422 đúng tham số.
func queryID(c *echo.Context, name string) (uint, error) {
	v := c.QueryParam(name)
	if v == "" {
		return 0, nil
	}
	id, err := strconv.ParseUint(v, 10, 63) // bitSize 63: id là bigint có dấu
	if err != nil || id == 0 {
		return 0, apperr.Invalid(name, "phải là số nguyên dương")
	}
	return uint(id), nil
}

// queryBool đọc tham số lọc true / false; rỗng = nil (không lọc), giá trị khác → 422.
func queryBool(c *echo.Context, name string) (*bool, error) {
	switch c.QueryParam(name) {
	case "":
		return nil, nil
	case "true":
		v := true
		return &v, nil
	case "false":
		v := false
		return &v, nil
	}
	return nil, apperr.Invalid(name, "phải là true hoặc false")
}
