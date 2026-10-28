package services

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// Các bước đăng nhập / đăng xuất / đổi mật khẩu dùng chung cho công dân và cán bộ.

// unavailable bọc lỗi Redis / kho đếm thành 503: client chỉ thấy message, lỗi gốc vẫn nằm trong log request và vẫn
// errors.Is được (vd. context.Canceled khi client ngắt kết nối).
func unavailable(message string, err error) error {
	return fmt.Errorf("%w: %w", apperr.Unavailable(message), err)
}

// maxLoginLength là độ dài tối đa của tên đăng nhập (email theo RFC 5321; CCCD ngắn hơn nhiều): chặn chuỗi rất dài
// trước khi đụng tới DB / kho đếm.
const maxLoginLength = 254

// Thông báo 429 cho từng loại thử mật khẩu.
const (
	msgTooManyLogins         = "Đăng nhập sai quá %d lần, vui lòng thử lại sau %d phút"
	msgTooManyPasswordChecks = "Nhập sai mật khẩu hiện tại quá %d lần, vui lòng thử lại sau %d phút"
)

// Lý do đăng nhập sai ghi vào activity log. Không ghi chuỗi tên đăng nhập người dùng gõ: hay bị gõ nhầm mật khẩu vào
// ô email / CCCD, và CCCD không được ghi đầy đủ.
const (
	loginFailedUnknownAccount = "Đăng nhập thất bại: tài khoản không tồn tại"
	loginFailedWrongPassword  = "Đăng nhập thất bại: sai mật khẩu"
	loginFailedLocked         = "Đăng nhập thất bại: tài khoản đã bị khóa"
)

// loginFailedEntry là dòng auth.login_failed: không có người thực hiện (chưa xác thực), đối tượng là tài khoản bị
// đăng nhập (id = 0 khi không tồn tại).
func loginFailedEntry(entityType string, accountID uint, reason string) ActivityEntry {
	return ActivityEntry{Action: models.ActionAuthLoginFailed, EntityType: entityType, EntityID: accountID, Description: reason}
}

// accountEntry là dòng log mà người thực hiện chính là tài khoản bị tác động (đăng nhập, đăng xuất).
func accountEntry(action string, actorType models.ActorType, entityType string, id uint, name, description string) ActivityEntry {
	return ActivityEntry{Action: action, EntityType: entityType, EntityID: id, Description: description,
		Actor: &ActivityActor{Type: actorType, ID: id, Name: name}}
}

// passwordChangeDescription phân biệt lần đổi bắt buộc (tài khoản tạo hộ / cấp mới / vừa reset) với lần tự đổi.
func passwordChangeDescription(forced bool) string {
	if forced {
		return "Đổi mật khẩu bắt buộc (tài khoản mới cấp hoặc vừa đặt lại mật khẩu)"
	}
	return "Tự đổi mật khẩu"
}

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

// savePassword lưu hash mới nếu hash hiện tại vẫn là oldHash, bỏ cờ bắt đổi mật khẩu và ghi thời điểm đổi (token ký
// trước đó bị thu hồi). Hash đã bị đổi ở request khác thì trả repository.ErrNotFound.
type savePassword func(ctx context.Context, id uint, oldHash, newHash string, changedAt time.Time) error

// msgPasswordChangedElsewhere: lần đổi mật khẩu khác (hoặc xóa tài khoản) xen vào giữa lúc kiểm và lúc lưu.
const msgPasswordChangedElsewhere = "Mật khẩu vừa được đổi ở phiên khác, vui lòng đăng nhập lại"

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
	// Trùng mật khẩu đang nhập cũng là lỗi nhập, so chuỗi trước khi tính lần thử: gửi lại nhiều lần không thành 429 "sai
	// mật khẩu hiện tại", và bớt một lần bcrypt. Mật khẩu hiện tại đúng thì chính là mật khẩu đã lưu, nên so chuỗi là đủ.
	if req.NewPassword == req.CurrentPassword {
		return nil, apperr.Invalid("new_password", "Mật khẩu mới phải khác mật khẩu hiện tại")
	}
	key := auth.PasswordChangeThrottleKey(typ, id)
	if err := registerAttempt(ctx, throttle, key, msgTooManyPasswordChecks); err != nil {
		return nil, err
	}
	if !auth.CheckPassword(currentHash, req.CurrentPassword) {
		return nil, apperr.Invalid("current_password", "Mật khẩu hiện tại không đúng")
	}

	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		return nil, fmt.Errorf("hash mật khẩu: %w", err)
	}
	// Xóa bộ đếm trước khi lưu: Redis lỗi thì dừng khi mật khẩu chưa đổi, không trả 503 cho một lần đổi đã xong.
	if err := resetAttempts(ctx, throttle, key); err != nil {
		return nil, err
	}
	// Cắt về micro giây như timestamptz: pwv của token mới phải khớp đúng mốc đọc lại từ DB.
	changedAt := now().Truncate(time.Microsecond)
	// Chỉ ghi khi hash vẫn là hash vừa kiểm: hai lần đổi song song thì một lần thua, không âm thầm ghi đè nhau.
	if err := save(ctx, id, currentHash, hash, changedAt); errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.Unauthorized(msgPasswordChangedElsewhere)
	} else if err != nil {
		return nil, err
	}
	token, claims, err := jwt.Sign(id, typ, &changedAt)
	if err != nil {
		return nil, fmt.Errorf("ký token: %w", err)
	}
	return &TokenResult{Token: token, Claims: claims}, nil
}
