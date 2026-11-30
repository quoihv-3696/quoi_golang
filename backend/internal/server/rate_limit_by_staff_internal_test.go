package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/ratelimit"
)

func newTestContext() *echo.Context {
	return echo.New().NewContext(httptest.NewRequest(http.MethodPost, "/x", nil), httptest.NewRecorder())
}

func TestByStaffID(t *testing.T) {
	c := newTestContext()
	auth.SetStaff(c, &models.StaffAccount{ID: 42})
	if got, err := byStaffID(c); err != nil || got != "42" {
		t.Errorf("byStaffID = %q, %v; muốn 42", got, err)
	}
	_, err := byStaffID(newTestContext())
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Status != http.StatusUnauthorized {
		t.Errorf("thiếu cán bộ trong context: err = %v; muốn 401", err)
	}
}

type panicLimiter struct{}

func (panicLimiter) Allow(context.Context, ratelimit.Policy, string) (ratelimit.Result, error) {
	panic("không được đếm khi chưa biết cán bộ")
}

// Thiếu cán bộ trong context: middleware trả 401 ngay, không gọi handler và không bỏ qua giới hạn (không đếm bucket nào).
func TestRateLimit_ByStaffIDWithoutStaffIs401(t *testing.T) {
	called := false
	h := RateLimit(panicLimiter{}, ratelimit.Policies(ratelimit.ProfileStandard).ChatSend, byStaffID)(
		func(*echo.Context) error { called = true; return nil })
	err := h(newTestContext())
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Status != http.StatusUnauthorized || called {
		t.Errorf("err = %v, handler gọi = %v; muốn 401 và không gọi handler", err, called)
	}
}
