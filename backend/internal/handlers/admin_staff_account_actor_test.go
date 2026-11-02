package handlers_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/handlers"
)

// Handler cần người thao tác (tự khóa / xóa / đổi vai trò / cấp lại mật khẩu) mà middleware chưa đặt cán bộ vào context thì 401, không
// chạm tới service.
func TestAdminStaffAccountHandler_RequiresActor(t *testing.T) {
	h := handlers.NewAdminStaffAccountHandler(nil)
	for name, handle := range map[string]echo.HandlerFunc{"Update": h.Update, "Lock": h.Lock, "Delete": h.Delete, "ResetPassword": h.ResetPassword} {
		c := echo.NewContext(httptest.NewRequest(http.MethodPatch, "/", nil), httptest.NewRecorder())
		var appErr *apperr.Error
		err := handle(c)
		if !errors.As(err, &appErr) || appErr.Status != http.StatusUnauthorized {
			t.Errorf("%s không có actor: err = %v; muốn 401", name, err)
		}
	}
}
