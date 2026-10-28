package server_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// downBlacklist giả kho token đã đăng xuất bị lỗi, trả đúng một lỗi để kiểm lỗi gốc còn được bọc (errors.Is).
type downBlacklist struct{ err error }

func (b downBlacklist) Revoke(context.Context, string, time.Time) error { return b.err }

func (b downBlacklist) IsRevoked(context.Context, string) (bool, error) { return false, b.err }

// Middleware không kiểm được blacklist thì trả 503 nhưng vẫn bọc lỗi gốc bằng %w: errors.Is(err, context.Canceled)
// ở tầng trên (log, xử lý client ngắt kết nối) phải còn dùng được, không chỉ còn chữ trong thông báo.
func TestSessionMiddleware_StoreErrorKeepsCause(t *testing.T) {
	errStore := errors.New("redis: i/o timeout")
	s := newAuthServer(t, downBlacklist{err: errStore})
	citizenToken, _ := s.registerAndLogin(t)
	createStaff(t, s.db, "can.bo@dvc.local", models.RoleStaff, nil)
	staffToken := s.staffToken(t, "can.bo@dvc.local")
	var got error
	s.e.HTTPErrorHandler = func(c *echo.Context, err error) {
		got = err
		apperr.Handler(c, err)
	}
	for path, token := range map[string]string{"/api/me": citizenToken, "/api/admin/me": staffToken} {
		got = nil
		res := testutil.Do(t, s.e, http.MethodGet, path, testutil.WithBearer(token))
		if res.Status != http.StatusServiceUnavailable || !errors.Is(got, errStore) {
			t.Errorf("GET %s khi blacklist lỗi: %d, err = %v; muốn 503 và errors.Is(err, lỗi gốc)", path, res.Status, got)
		}
	}
}
