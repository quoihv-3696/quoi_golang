package services

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
)

// Các bước đăng nhập / đăng xuất / đổi mật khẩu dùng chung cho công dân và cán bộ.

// unavailable bọc lỗi Redis / kho đếm thành 503: client chỉ thấy message, lỗi gốc vẫn nằm trong log request.
func unavailable(message string, err error) error {
	return fmt.Errorf("%w: %v", apperr.Unavailable(message), err)
}

// maxLoginLength là độ dài tối đa của tên đăng nhập (email theo RFC 5321; CCCD ngắn hơn nhiều): chặn chuỗi rất dài
// trước khi đụng tới DB / kho đếm.
const maxLoginLength = 254

// Thông báo 429 cho từng loại thử mật khẩu.
const (
	msgTooManyLogins         = "Đăng nhập sai quá %d lần, vui lòng thử lại sau %d phút"
	msgTooManyPasswordChecks = "Nhập sai mật khẩu hiện tại quá %d lần, vui lòng thử lại sau %d phút"
)

// registerAttempt ghi một lần thử TRƯỚC khi kiểm mật khẩu: vượt giới hạn thì 429 (kèm Retry-After), kho đếm lỗi thì
// 503. Ghi trước nên request song song cũng không được kiểm mật khẩu quá auth.LoginMaxFailures lần.
func registerAttempt(ctx context.Context, throttle auth.LoginThrottle, key, tooMany string) error {
	wait, err := throttle.Attempt(ctx, key)
	if err != nil {
		return unavailable("Chưa kiểm tra được giới hạn thử mật khẩu, vui lòng thử lại", err)
	}
	if wait > 0 {
		return apperr.TooManyRequests(fmt.Sprintf(tooMany, auth.LoginMaxFailures, int(math.Ceil(wait.Minutes()))), wait)
	}
	return nil
}

// resetAttempts xóa bộ đếm khi mật khẩu đúng: các lần sai trước không còn tính.
func resetAttempts(ctx context.Context, throttle auth.LoginThrottle, key string) error {
	if err := throttle.Reset(ctx, key); err != nil {
		return unavailable("Chưa xử lý được yêu cầu, vui lòng thử lại", err)
	}
	return nil
}

// revokeToken chặn token tới khi nó hết hạn. Redis lỗi thì báo 503: không được giả vờ đã đăng xuất.
func revokeToken(ctx context.Context, blacklist auth.TokenBlacklist, claims *auth.Claims) error {
	if err := blacklist.Revoke(ctx, claims.ID, claims.ExpiresAt.Time); err != nil {
		return unavailable("Chưa đăng xuất được, vui lòng thử lại", err)
	}
	return nil
}

// TokenResult là token vừa cấp (đăng nhập lại sau khi đổi mật khẩu).
type TokenResult struct {
	Token  string
	Claims *auth.Claims
}

// savePassword lưu hash mới, bỏ cờ bắt đổi mật khẩu và ghi thời điểm đổi (token cấp trước đó bị thu hồi).
type savePassword func(ctx context.Context, id uint, hash string, changedAt time.Time) error

// changePassword kiểm mật khẩu hiện tại và mật khẩu mới (lỗi theo từng ô, 422), lưu rồi cấp token mới:
// mọi token cũ, kể cả token đang dùng, bị thu hồi qua password_changed_at.
// Sai mật khẩu hiện tại quá 5 lần trong 15 phút thì 429 (đếm theo tài khoản).
func changePassword(ctx context.Context, jwt *auth.JWT, throttle auth.LoginThrottle, now func() time.Time, typ auth.TokenType,
	id uint, currentHash string, req dto.ChangePasswordRequest, save savePassword) (*TokenResult, error) {
	// Mật khẩu mới không hợp lệ thì báo ngay, không tính lần thử: không so mật khẩu nào nên không dò được gì,
	// và nhập mật khẩu mới yếu vài lần không làm khóa chức năng đổi mật khẩu.
	if reason := auth.ValidatePassword(req.NewPassword); reason != "" {
		return nil, apperr.Invalid("new_password", reason)
	}
	key := auth.PasswordChangeThrottleKey(typ, id)
	if err := registerAttempt(ctx, throttle, key, msgTooManyPasswordChecks); err != nil {
		return nil, err
	}
	fields := map[string]string{}
	if !auth.CheckPassword(currentHash, req.CurrentPassword) {
		fields["current_password"] = "Mật khẩu hiện tại không đúng"
	} else if auth.CheckPassword(currentHash, req.NewPassword) {
		fields["new_password"] = "Mật khẩu mới phải khác mật khẩu hiện tại"
	}
	if len(fields) > 0 {
		return nil, apperr.Validation(fields)
	}

	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		return nil, fmt.Errorf("hash mật khẩu: %w", err)
	}
	// Xóa bộ đếm trước khi lưu: Redis lỗi thì dừng khi mật khẩu chưa đổi, không trả 503 cho một lần đổi đã xong.
	if err := resetAttempts(ctx, throttle, key); err != nil {
		return nil, err
	}
	// Mốc đổi mật khẩu lấy sau khi băm (bcrypt ~50ms): token cấp trong lúc băm cũng phải bị thu hồi.
	if err := save(ctx, id, hash, now()); err != nil {
		return nil, err
	}
	token, claims, err := jwt.Sign(id, typ)
	if err != nil {
		return nil, fmt.Errorf("ký token: %w", err)
	}
	return &TokenResult{Token: token, Claims: claims}, nil
}
