package auth

import (
	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// Actor là tài khoản đang thao tác trong request, do middleware xác thực đặt vào context.
type Actor struct {
	Type models.ActorType
	ID   uint
	Name string
	// Role chỉ có với cán bộ (rỗng với công dân), dùng cho phân quyền theo route.
	Role models.StaffRole
	// MustChangePassword = true thì chỉ được đổi mật khẩu, xem thông tin mình và đăng xuất.
	MustChangePassword bool
	Claims             *Claims
}

const (
	claimsKey  = "auth.claims"
	citizenKey = "auth.citizen"
	staffKey   = "auth.staff"
)

// SetClaims lưu token đã kiểm của request (kể cả khi chưa đọc tài khoản, vd. lúc đăng xuất).
func SetClaims(c *echo.Context, claims *Claims) {
	c.Set(claimsKey, claims)
}

// ClaimsFrom lấy token đã kiểm của request; false khi route không qua middleware xác thực.
func ClaimsFrom(c *echo.Context) (*Claims, bool) {
	claims, err := echo.ContextGet[*Claims](c, claimsKey)
	return claims, err == nil && claims != nil
}

// SetActor gắn Actor vào request context: handler đọc qua ActorFrom, service (vd. activity log) qua ActorFromContext.
func SetActor(c *echo.Context, a Actor) {
	r := c.Request()
	c.SetRequest(r.WithContext(WithActor(r.Context(), a)))
}

// ActorFrom lấy Actor của request; false khi route không qua middleware xác thực.
func ActorFrom(c *echo.Context) (Actor, bool) {
	return ActorFromContext(c.Request().Context())
}

// SetCitizen lưu công dân middleware vừa đọc để kiểm khóa / xóa, handler dùng lại thay vì query lần nữa.
func SetCitizen(c *echo.Context, citizen *models.Citizen) {
	c.Set(citizenKey, citizen)
}

// CitizenFrom lấy công dân đang đăng nhập; false khi route không qua middleware xác thực công dân.
func CitizenFrom(c *echo.Context) (*models.Citizen, bool) {
	citizen, err := echo.ContextGet[*models.Citizen](c, citizenKey)
	return citizen, err == nil && citizen != nil
}

// SetStaff lưu cán bộ (kèm phòng ban) middleware vừa đọc, handler dùng lại thay vì query lần nữa.
func SetStaff(c *echo.Context, staff *models.StaffAccount) {
	c.Set(staffKey, staff)
}

// StaffFrom lấy cán bộ đang đăng nhập; false khi route không qua middleware xác thực cán bộ.
func StaffFrom(c *echo.Context) (*models.StaffAccount, bool) {
	staff, err := echo.ContextGet[*models.StaffAccount](c, staffKey)
	return staff, err == nil && staff != nil
}
