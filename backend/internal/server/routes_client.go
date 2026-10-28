package server

import (
	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/handlers"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// registerClientRoutes đăng ký API cho công dân: /api/auth/* (đăng ký, đăng nhập, đăng xuất) và /api/me/*.
func registerClientRoutes(api *echo.Group, deps Deps) {
	citizens := repository.NewCitizenRepository(deps.DB)
	h := handlers.NewCitizenAuthHandler(services.NewCitizenAuthService(citizens, deps.JWT, deps.Blacklist))
	citizen := requireCitizen(deps.JWT, deps.Blacklist, citizens)
	session := citizenSession(deps.JWT, deps.Blacklist)

	authGroup := api.Group("/auth")
	authGroup.POST("/register", h.Register)
	authGroup.POST("/login", h.Login)
	authGroup.POST("/logout", h.Logout, session) // tài khoản bị khóa / đã xóa vẫn đăng xuất được

	me := api.Group("/me", citizen)
	me.GET("", h.Me)
}
