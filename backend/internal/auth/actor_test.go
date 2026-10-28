package auth_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

func newContext() *echo.Context {
	return echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/", nil), httptest.NewRecorder())
}

// Route không qua middleware xác thực thì không có claims / actor / công dân; middleware đặt vào thì handler đọc lại đúng.
func TestClaimsAndActor_FromContext(t *testing.T) {
	c := newContext()
	if _, ok := auth.ClaimsFrom(c); ok {
		t.Error("chưa qua middleware mà ClaimsFrom vẫn trả ok")
	}
	if _, ok := auth.ActorFrom(c); ok {
		t.Error("chưa qua middleware mà ActorFrom vẫn trả ok")
	}
	if _, ok := auth.CitizenFrom(c); ok {
		t.Error("chưa qua middleware mà CitizenFrom vẫn trả ok")
	}

	auth.SetClaims(c, nil)
	if _, ok := auth.ClaimsFrom(c); ok {
		t.Error("claims nil không được coi là đã xác thực")
	}
	auth.SetCitizen(c, nil)
	if _, ok := auth.CitizenFrom(c); ok {
		t.Error("công dân nil không được coi là đã xác thực")
	}
	citizen := &models.Citizen{ID: 7}
	auth.SetCitizen(c, citizen)
	if got, ok := auth.CitizenFrom(c); !ok || got != citizen {
		t.Errorf("CitizenFrom = %v, %v; muốn công dân vừa đặt", got, ok)
	}

	claims := &auth.Claims{Type: auth.TokenCitizen}
	claims.Subject = "7"
	auth.SetClaims(c, claims)
	actor := auth.Actor{Type: models.ActorCitizen, ID: 7, Name: "Nguyễn Văn An", Claims: claims}
	auth.SetActor(c, actor)
	if got, ok := auth.ClaimsFrom(c); !ok || got != claims {
		t.Errorf("ClaimsFrom = %v, %v; muốn claims vừa đặt", got, ok)
	}
	if got, ok := auth.ActorFrom(c); !ok || got != actor {
		t.Errorf("ActorFrom = %+v, %v; muốn %+v", got, ok, actor)
	}
}

func TestClaims_AccountID(t *testing.T) {
	for _, sub := range []string{"", "0", "abc", "-1", "18446744073709551616"} {
		c := &auth.Claims{}
		c.Subject = sub
		if _, err := c.AccountID(); !errors.Is(err, auth.ErrInvalidToken) {
			t.Errorf("sub %q: err = %v, muốn ErrInvalidToken", sub, err)
		}
	}
	c := &auth.Claims{}
	c.Subject = "42"
	if id, err := c.AccountID(); err != nil || id != 42 {
		t.Errorf("sub 42: id = %d, err = %v", id, err)
	}
}

// Đăng nhập sai CCCD phải chậm ngang sai mật khẩu, nếu không đo thời gian là biết CCCD nào đã có tài khoản.
// Lấy lần nhanh nhất của mỗi bên để bớt nhiễu khi máy đang bận.
func TestSpendPasswordCheck_CostsLikeRealCheck(t *testing.T) {
	hash, err := auth.HashPassword("mat-khau-that")
	if err != nil {
		t.Fatal(err)
	}
	fastest := func(f func()) time.Duration {
		best := time.Duration(1<<63 - 1)
		for range 3 {
			start := time.Now()
			f()
			best = min(best, time.Since(start))
		}
		return best
	}
	spend := fastest(func() { auth.SpendPasswordCheck("sai") })
	realCheck := fastest(func() { auth.CheckPassword(hash, "sai") })
	if spend < realCheck/3 {
		t.Errorf("SpendPasswordCheck mất %v, so mật khẩu thật mất %v: quá nhanh, lộ CCCD nào đã có tài khoản", spend, realCheck)
	}
}
