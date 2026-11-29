package server

import (
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/handlers"
	"github.com/awesome-academy/quoi_golang/backend/internal/ratelimit"
)

// rateResultKey giữ kết quả chặt nhất trong các bucket request đã đi qua (middleware và bucket định danh trong handler)
// để header X-RateLimit-* luôn báo bucket chặt nhất, không phải bucket kiểm sau cùng.
const rateResultKey = "ratelimit.result"

// RateLimit kiểm bucket p (GCRA trên Redis) theo subject của request. Không dùng middleware.RateLimiter của Echo: kho
// in-memory (mỗi instance đếm riêng) và không có Retry-After. l nil = không giới hạn (test không cần Redis). subject trả
// "" = bỏ bucket này cho request đó; trả lỗi thì lỗi đó là response.
func RateLimit(l ratelimit.Limiter, p ratelimit.Policy, subject func(*echo.Context) (string, error)) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		if l == nil {
			return next
		}
		return func(c *echo.Context) error {
			key, err := subject(c)
			if err != nil {
				return err
			}
			if err := checkLimit(c, l, p, key); err != nil {
				return err
			}
			return next(c)
		}
	}
}

// authLimits dựng các bucket kiểm trong handler / service của một loại tài khoản. l nil = không giới hạn.
//   - Login: định danh đăng nhập (cần body nên không đặt ở middleware được) được trim + chữ thường rồi băm; trống thì
//     bỏ qua để service trả 422 như cũ.
//   - RefreshFamily: family_id (UUID ngẫu nhiên, không dùng thay refresh token được) làm subject luôn.
func authLimits(l ratelimit.Limiter, p ratelimit.AuthPolicies) handlers.AuthLimits {
	if l == nil {
		return handlers.AuthLimits{}
	}
	return handlers.AuthLimits{
		Login: func(c *echo.Context, identifier string) error {
			id := strings.ToLower(strings.TrimSpace(identifier))
			if id == "" {
				return nil
			}
			return checkLimit(c, l, p.LoginID, ratelimit.HashSubject(id))
		},
		RefreshFamily: func(c *echo.Context, familyID string) error {
			return checkLimit(c, l, p.RefreshFamily, familyID)
		},
	}
}

// byClientIP: subject là IP client do clientIPExtractor chọn (chỉ tin X-Forwarded-For từ TRUSTED_PROXIES); IPv6 theo /64.
func byClientIP(c *echo.Context) (string, error) {
	return ratelimit.IPKey(c.RealIP()), nil
}

// byStaffID: subject là id cán bộ đang đăng nhập (do requireStaff đặt). Không có cán bộ trong context thì trả 401, không bao
// giờ bỏ qua giới hạn (subject rỗng sẽ bị checkLimit bỏ qua).
func byStaffID(c *echo.Context) (string, error) {
	staff, ok := auth.StaffFrom(c)
	if !ok {
		return "", apperr.Unauthorized("Chưa đăng nhập")
	}
	return strconv.FormatUint(uint64(staff.ID), 10), nil
}

// checkLimit kiểm một bucket rồi gắn header. Kho đếm lỗi: policy FailOpen thì ghi log và cho qua, còn lại 503 (không
// được bỏ qua giới hạn của login / register khi Redis hỏng).
func checkLimit(c *echo.Context, l ratelimit.Limiter, p ratelimit.Policy, subject string) error {
	if subject == "" {
		return nil
	}
	ctx := c.Request().Context()
	res, err := l.Allow(ctx, p, subject)
	if err != nil {
		if p.FailOpen {
			slog.WarnContext(ctx, "không kiểm tra được rate limit, cho qua", slog.String("policy", p.Name), slog.Any("error", err))
			return nil
		}
		if ctx.Err() == nil { // client tự hủy request thì không phải sự cố kho đếm (apperr.Handler trả 499)
			slog.ErrorContext(ctx, "không kiểm tra được rate limit", slog.String("policy", p.Name), slog.Any("error", err))
		}
		return fmt.Errorf("%w: %w", apperr.Unavailable("Chưa kiểm tra được giới hạn tần suất, vui lòng thử lại"), err)
	}
	return applyLimit(c, res)
}

// applyLimit gộp kết quả với các bucket request đã qua (giữ bucket chặt nhất), gắn X-RateLimit-Limit / -Remaining /
// -Reset (giây tới khi bucket đầy lại) và trả 429 kèm Retry-After khi bị chặn.
func applyLimit(c *echo.Context, res ratelimit.Result) error {
	if prev, ok := c.Get(rateResultKey).(ratelimit.Result); ok {
		res = ratelimit.Tighter(prev, res)
	}
	c.Set(rateResultKey, res)
	h := c.Response().Header()
	h.Set("X-RateLimit-Limit", strconv.Itoa(res.Limit))
	h.Set("X-RateLimit-Remaining", strconv.Itoa(res.Remaining))
	h.Set("X-RateLimit-Reset", strconv.Itoa(ceilSeconds(res.ResetAfter)))
	if res.Allowed {
		return nil
	}
	msg := fmt.Sprintf("Bạn thao tác quá nhanh, vui lòng thử lại sau %d giây", ceilSeconds(res.RetryAfter))
	return apperr.TooManyRequests(msg, res.RetryAfter)
}

// ceilSeconds làm tròn lên theo giây như Retry-After (0,2 giây → 1); không âm.
func ceilSeconds(d time.Duration) int {
	if d <= 0 {
		return 0
	}
	return int(math.Ceil(d.Seconds()))
}
