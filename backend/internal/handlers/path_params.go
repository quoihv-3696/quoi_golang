package handlers

import (
	"strconv"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// pathID đọc tham số đường dẫn là id dương; sai định dạng (vd. /departments/abc) coi như không tìm thấy (404).
func pathID(c *echo.Context, name, notFound string) (uint, error) {
	id, err := strconv.ParseUint(c.Param(name), 10, 63) // bitSize 63: id là bigint có dấu
	if err != nil || id == 0 {
		return 0, apperr.NotFound(notFound)
	}
	return uint(id), nil
}

// currentStaff là cán bộ đang đăng nhập do requireStaff đặt vào context.
func currentStaff(c *echo.Context) (*models.StaffAccount, error) {
	staff, ok := auth.StaffFrom(c)
	if !ok {
		return nil, apperr.Unauthorized("Chưa đăng nhập")
	}
	return staff, nil
}

// currentCitizen là công dân đang đăng nhập do requireCitizen đặt vào context (vừa đọc lại ở chính request này).
func currentCitizen(c *echo.Context) (*models.Citizen, error) {
	citizen, ok := auth.CitizenFrom(c)
	if !ok {
		return nil, apperr.Unauthorized("Chưa đăng nhập")
	}
	return citizen, nil
}
