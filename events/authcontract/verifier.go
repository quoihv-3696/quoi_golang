package authcontract

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"strconv"

	"github.com/redis/go-redis/v9"
)

// ErrTokenRevoked: token hợp lệ về chữ ký nhưng đã bị thu hồi (đăng xuất theo jti, hoặc mốc thu hồi theo tài khoản mới
// hơn pwv của token).
var ErrTokenRevoked = errors.New("token đã bị thu hồi")

// RevocationStore đọc trạng thái thu hồi do API ghi (key ở keys.go).
type RevocationStore interface {
	// IsRevoked: token jti đã đăng xuất.
	IsRevoked(ctx context.Context, jti string) (bool, error)
	// AccountCutoff trả mốc thu hồi (micro giây Unix) của tài khoản; ok = false khi không có mốc.
	AccountCutoff(ctx context.Context, typ TokenType, id uint) (cutoff int64, ok bool, err error)
}

// Verifier kiểm access token cho bên không giữ khóa riêng (gateway WebSocket): chữ ký EdDSA + hạn + trường bắt buộc (Parse),
// rồi thu hồi theo jti và theo tài khoản. Cùng code với test hợp đồng phía API (backend/internal/auth/gateway_contract_test.go).
type Verifier struct {
	pub   ed25519.PublicKey
	store RevocationStore
}

// NewVerifier: pub là khóa công khai (ParsePublicKey), store đọc key thu hồi.
func NewVerifier(pub ed25519.PublicKey, store RevocationStore) *Verifier {
	return &Verifier{pub: pub, store: store}
}

// Verify trả claims của token dùng được. Lỗi: ErrInvalidToken (token sai / hết hạn), ErrTokenRevoked (đã thu hồi), hoặc
// lỗi đọc store (Redis) — bên gọi phân biệt để trả mã khác nhau (từ chối vs lỗi nội bộ).
func (v *Verifier) Verify(ctx context.Context, token string) (*Claims, error) {
	claims, err := Parse(v.pub, token)
	if err != nil {
		return nil, ErrInvalidToken
	}
	revoked, err := v.store.IsRevoked(ctx, claims.ID)
	if err != nil {
		return nil, fmt.Errorf("đọc blacklist token: %w", err)
	}
	if revoked {
		return nil, ErrTokenRevoked
	}
	id, _ := claims.AccountID() // Parse đã kiểm sub hợp lệ
	cutoff, ok, err := v.store.AccountCutoff(ctx, claims.Type, id)
	if err != nil {
		return nil, fmt.Errorf("đọc mốc thu hồi tài khoản: %w", err)
	}
	if ok && claims.PasswordVersion < cutoff {
		return nil, ErrTokenRevoked
	}
	return claims, nil
}

// RedisRevocationStore đọc key thu hồi trong Redis của API.
type RedisRevocationStore struct {
	client *redis.Client
}

var _ RevocationStore = (*RedisRevocationStore)(nil)

func NewRedisRevocationStore(client *redis.Client) *RedisRevocationStore {
	return &RedisRevocationStore{client: client}
}

func (s *RedisRevocationStore) IsRevoked(ctx context.Context, jti string) (bool, error) {
	n, err := s.client.Exists(ctx, RevokedTokenKey(jti)).Result()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *RedisRevocationStore) AccountCutoff(ctx context.Context, typ TokenType, id uint) (int64, bool, error) {
	raw, err := s.client.Get(ctx, RevokedAccountKey(typ, id)).Result()
	if errors.Is(err, redis.Nil) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	cutoff, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, false, fmt.Errorf("mốc thu hồi %q không phải số: %w", raw, err)
	}
	return cutoff, true, nil
}
