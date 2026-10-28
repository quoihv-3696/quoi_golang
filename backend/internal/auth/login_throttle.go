package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	// LoginMaxFailures lần thử trong LoginFailureWindow (tính từ lần thử đầu) thì chặn tới hết cửa sổ.
	// Đăng nhập / đổi mật khẩu đúng thì xóa bộ đếm nên thực chất đây là số lần sai.
	LoginMaxFailures   = 5
	LoginFailureWindow = 15 * time.Minute
	attemptKeyPrefix   = "auth:attempts:"
)

// LoginThrottle giới hạn số lần thử mật khẩu theo key. Lỗi trả về là lỗi kho đếm: nơi gọi phải dừng (503),
// không được bỏ qua giới hạn.
type LoginThrottle interface {
	// Attempt ghi một lần thử TRƯỚC khi kiểm mật khẩu và trả thời gian còn bị chặn nếu đã vượt giới hạn (0 = được
	// kiểm). Ghi trước rồi mới kiểm nên gửi song song cũng không quá LoginMaxFailures lần kiểm mật khẩu mỗi cửa sổ.
	Attempt(ctx context.Context, key string) (time.Duration, error)
	// Reset xóa bộ đếm khi mật khẩu đúng.
	Reset(ctx context.Context, key string) error
}

// LoginThrottleKey là key đếm đăng nhập theo (loại tài khoản, tên đăng nhập, IP). Tên đăng nhập so không phân biệt
// hoa thường như lúc tìm tài khoản và được băm: key luôn ngắn dù client gửi chuỗi rất dài (không làm đầy Redis).
// ip là IP kết nối trực tiếp: header X-Forwarded-For do client tự gửi được nên không dùng (phase 05).
func LoginThrottleKey(typ TokenType, login, ip string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(login))))
	return attemptKeyPrefix + "login:" + string(typ) + ":" + hex.EncodeToString(sum[:16]) + ":" + ip
}

// PasswordChangeThrottleKey đếm lần nhập sai mật khẩu hiện tại khi đổi mật khẩu, theo tài khoản: người cầm token
// bị lộ không dò được mật khẩu hiện tại để chiếm hẳn tài khoản.
func PasswordChangeThrottleKey(typ TokenType, accountID uint) string {
	return attemptKeyPrefix + "password-change:" + string(typ) + ":" + strconv.FormatUint(uint64(accountID), 10)
}

type RedisLoginThrottle struct {
	rdb *redis.Client
}

var _ LoginThrottle = (*RedisLoginThrottle)(nil)

func NewRedisLoginThrottle(rdb *redis.Client) *RedisLoginThrottle {
	return &RedisLoginThrottle{rdb: rdb}
}

// Attempt tăng bộ đếm trong một transaction; hạn 15 phút chỉ đặt ở lần thử đầu (EXPIRE NX) nên cửa sổ không bị
// kéo dài, kể cả khi đang bị chặn mà vẫn gửi tiếp.
func (t *RedisLoginThrottle) Attempt(ctx context.Context, key string) (time.Duration, error) {
	var count *redis.IntCmd
	var ttl *redis.DurationCmd
	_, err := t.rdb.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		count = pipe.Incr(ctx, key)
		pipe.ExpireNX(ctx, key, LoginFailureWindow)
		ttl = pipe.PTTL(ctx, key)
		return nil
	})
	if err != nil {
		return 0, err
	}
	if count.Val() <= LoginMaxFailures {
		return 0, nil
	}
	if wait := ttl.Val(); wait > 0 {
		return wait, nil
	}
	return LoginFailureWindow, nil
}

func (t *RedisLoginThrottle) Reset(ctx context.Context, key string) error {
	return t.rdb.Del(ctx, key).Err()
}
