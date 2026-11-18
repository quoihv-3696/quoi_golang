package server

import (
	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/handlers"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// registerServiceTypeRoutes: manager + super admin xem nhóm / dịch vụ và quản lý cán bộ phụ trách (manager chỉ dịch vụ
// phòng mình, kiểm ở service); tạo / sửa / xóa nhóm và dịch vụ chỉ super admin.
func registerServiceTypeRoutes(managers, superAdmin *echo.Group, deps Deps, activity *services.ActivityLogService) {
	store := repository.NewServiceTypeStore(deps.DB)
	categories := handlers.NewAdminServiceCategoryHandler(services.NewServiceCategoryService(store, activity, catalogInvalidator(deps.CatalogCache)))
	serviceTypes := handlers.NewAdminServiceTypeHandler(services.NewServiceTypeService(store, activity, catalogInvalidator(deps.CatalogCache)))
	assignees := handlers.NewAdminServiceAssigneeHandler(services.NewServiceAssignmentService(store, activity))

	managers.GET("/service-categories", categories.List)
	superAdmin.POST("/service-categories", categories.Create)
	superAdmin.PUT("/service-categories/:id", categories.Update)
	superAdmin.DELETE("/service-categories/:id", categories.Delete)

	managers.GET("/service-types", serviceTypes.List)
	managers.GET("/service-types/:id", serviceTypes.Get)
	superAdmin.POST("/service-types", serviceTypes.Create)
	superAdmin.PUT("/service-types/:id", serviceTypes.Update)
	superAdmin.DELETE("/service-types/:id", serviceTypes.Delete)

	managers.GET("/service-types/:id/assignees", assignees.List)
	managers.POST("/service-types/:id/assignees", assignees.Add)
	managers.DELETE("/service-types/:id/assignees/:staffAccountId", assignees.Remove)
}
