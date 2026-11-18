package server

import (
	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/handlers"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// registerDepartmentRoutes: manager + super admin đọc (manager chỉ phòng mình, kiểm ở service); ghi chỉ super admin.
func registerDepartmentRoutes(managers, superAdmin *echo.Group, deps Deps, activity *services.ActivityLogService) {
	store := repository.NewDepartmentStore(deps.DB)
	departments := handlers.NewAdminDepartmentHandler(services.NewDepartmentService(store, activity, catalogInvalidator(deps.CatalogCache)))
	staff := handlers.NewAdminDepartmentStaffHandler(services.NewDepartmentMembershipService(store, activity))

	managers.GET("/departments", departments.List)
	managers.GET("/departments/:id", departments.Get)
	managers.GET("/departments/:id/staff", staff.Members)

	superAdmin.POST("/departments", departments.Create)
	superAdmin.PUT("/departments/:id", departments.Update)
	superAdmin.DELETE("/departments/:id", departments.Delete)
	superAdmin.GET("/departments/:id/staff-candidates", staff.Candidates)
	superAdmin.POST("/departments/:id/staff", staff.Add)
	superAdmin.DELETE("/departments/:id/staff/:staffAccountId", staff.Remove)
}
