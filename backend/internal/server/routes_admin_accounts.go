package server

import (
	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/handlers"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// registerAccountRoutes: quản lý tài khoản công dân và cán bộ, chỉ super admin.
func registerAccountRoutes(superAdmin *echo.Group, deps Deps, activity *services.ActivityLogService, revoker *services.AccountSessionRevoker) {
	citizens := handlers.NewAdminCitizenHandler(
		services.NewCitizenAdminService(repository.NewCitizenStore(deps.DB), activity, deps.AccountEmails, revoker))
	staff := handlers.NewAdminStaffAccountHandler(
		services.NewStaffAccountAdminService(repository.NewDepartmentStore(deps.DB), activity, deps.AccountEmails, revoker))

	superAdmin.GET("/citizens", citizens.List)
	superAdmin.POST("/citizens", citizens.Create)
	superAdmin.GET("/citizens/:id", citizens.Get)
	superAdmin.PUT("/citizens/:id", citizens.Update)
	superAdmin.PATCH("/citizens/:id/lock", citizens.Lock)
	superAdmin.PATCH("/citizens/:id/unlock", citizens.Unlock)
	superAdmin.PATCH("/citizens/:id/password", citizens.ResetPassword)
	superAdmin.DELETE("/citizens/:id", citizens.Delete)

	superAdmin.GET("/staff-accounts", staff.List)
	superAdmin.POST("/staff-accounts", staff.Create)
	superAdmin.GET("/staff-accounts/:id", staff.Get)
	superAdmin.PUT("/staff-accounts/:id", staff.Update)
	superAdmin.PATCH("/staff-accounts/:id/lock", staff.Lock)
	superAdmin.PATCH("/staff-accounts/:id/unlock", staff.Unlock)
	superAdmin.PATCH("/staff-accounts/:id/password", staff.ResetPassword)
	superAdmin.DELETE("/staff-accounts/:id", staff.Delete)
}
