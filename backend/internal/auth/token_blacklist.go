package auth

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// TokenBlacklist giữ jti của token đã đăng xuất cho tới khi token tự hết hạn.
type TokenBlacklist interface {
	Revoke(ctx context.Context, jti string, expiresAt time.Time) error
	IsRevoked(ctx context.Context, jti string) (bool, error)
}

const revokedKeyPrefix = "auth:revoked:"

type RedisBlacklist struct {
	client *redis.Client
}

var _ TokenBlacklist = (*RedisBlacklist)(nil)

func NewRedisBlacklist(client *redis.Client) *RedisBlacklist {
	return &RedisBlacklist{client: client}
}

// Revoke lưu jti với TTL bằng thời gian còn lại của token: hết hạn rồi thì token tự vô hiệu, không cần giữ key.
func (b *RedisBlacklist) Revoke(ctx context.Context, jti string, expiresAt time.Time) error {
	ttl := time.Until(expiresAt)
	if ttl <= 0 {
		return nil
	}
	return b.client.Set(ctx, revokedKeyPrefix+jti, 1, ttl).Err()
}

func (b *RedisBlacklist) IsRevoked(ctx context.Context, jti string) (bool, error) {
	n, err := b.client.Exists(ctx, revokedKeyPrefix+jti).Result()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// AccountCutoffStore ghi mốc thu hồi theo tài khoản cho bên kiểm token không đọc DB (gateway, phase 07): token của
// tài khoản có pwv nhỏ hơn mốc thì bị chặn.
type AccountCutoffStore interface {
	SetAccountCutoff(ctx context.Context, typ TokenType, id uint, cutoffMicro int64, ttl time.Duration) error
}

var _ AccountCutoffStore = (*RedisBlacklist)(nil)

const accountCutoffKeyPrefix = "auth:revoked-acct:"

// AccountCutoffKey là key Redis giữ mốc thu hồi của một tài khoản (giá trị = mốc, micro giây Unix).
func AccountCutoffKey(typ TokenType, id uint) string {
	return fmt.Sprintf("%s%s:%d", accountCutoffKeyPrefix, typ, id)
}

// setCutoffMax ghi mốc chỉ khi key chưa có hoặc mốc đang lưu nhỏ hơn mốc mới, và luôn đặt lại TTL khi ghi. Một script
// Lua nên atomic: hai lần thu hồi đồng thời (đổi mật khẩu + khóa) không thể để mốc cũ ghi đè mốc mới.
var setCutoffMax = redis.NewScript(`
local cur = redis.call('GET', KEYS[1])
if cur and tonumber(cur) >= tonumber(ARGV[1]) then
  return 0
end
redis.call('SET', KEYS[1], ARGV[1], 'PX', ARGV[2])
return 1`)

// SetAccountCutoff ghi mốc thu hồi với TTL bằng thời hạn access token (token cũ hơn thế đã tự hết hạn nên không cần giữ
// key). Mốc chỉ tăng: ghi mốc nhỏ hơn mốc đang lưu là no-op, để thu hồi muộn hơn không bị thu hồi sớm hơn ghi đè.
func (b *RedisBlacklist) SetAccountCutoff(ctx context.Context, typ TokenType, id uint, cutoffMicro int64, ttl time.Duration) error {
	return setCutoffMax.Run(ctx, b.client, []string{AccountCutoffKey(typ, id)}, cutoffMicro, ttl.Milliseconds()).Err()
}
