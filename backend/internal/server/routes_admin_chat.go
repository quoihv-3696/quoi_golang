package server

import (
	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/handlers"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// registerChatRoutes: chat nội bộ giữa cán bộ, mọi role. Quyền từng thread do ChatAccess quyết định (404 khi không có
// quyền); gửi tin và tra danh bạ có rate limit theo id cán bộ (byStaffID).
func registerChatRoutes(allStaff *echo.Group, deps Deps) {
	h := handlers.NewAdminChatHandler(services.NewChatService(repository.NewApplicationStore(deps.DB)))
	rl, limits := deps.RateLimiter, deps.RatePolicies
	allStaff.GET("/chat/threads", h.ListThreads)
	allStaff.POST("/chat/threads/direct", h.OpenDirect)
	allStaff.POST("/applications/:id/chat-thread", h.OpenApplicationThread)
	allStaff.GET("/chat/threads/:id/messages", h.ListMessages)
	allStaff.POST("/chat/threads/:id/messages", h.Send, RateLimit(rl, limits.ChatSend, byStaffID))
	allStaff.PUT("/chat/threads/:id/read", h.MarkRead)
	allStaff.GET("/chat/unread-count", h.UnreadCount)
	allStaff.GET("/chat/contacts", h.Contacts, RateLimit(rl, limits.ChatContacts, byStaffID))
}
