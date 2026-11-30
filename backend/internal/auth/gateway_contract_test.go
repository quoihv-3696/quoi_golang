package auth_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
	"github.com/awesome-academy/quoi_golang/events/authcontract"
)

// Hợp đồng với gateway WebSocket (notification-service): token do API ký, blacklist / mốc thu hồi do API ghi vào Redis
// phải được authcontract.Verifier (đúng code gateway dùng, chỉ giữ khóa công khai) hiểu y như API. Đổi định dạng token,
// key Redis hay cách so pwv ở một bên mà quên bên kia thì test này đỏ.
func TestGatewayContract_VerifierAcceptsAPITokensAndHonorsAPIRevocations(t *testing.T) {
	ctx := context.Background()
	client := testutil.Redis(t)
	priv, apiPub, err := auth.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	jwt, err := auth.NewJWT(priv, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := authcontract.ParsePublicKey(auth.EncodePublicKey(apiPub))
	if err != nil {
		t.Fatal(err)
	}
	verifier := authcontract.NewVerifier(pub, authcontract.NewRedisRevocationStore(client))
	blacklist := auth.NewRedisBlacklist(client)

	// Mỗi lần chạy một tài khoản riêng để mốc thu hồi của lần chạy trước (TTL 1 phút) không ảnh hưởng.
	accountID := uint(time.Now().UnixNano()%1_000_000_000) + 1
	changedAt := time.Now().Add(-time.Hour).Truncate(time.Microsecond)

	token, claims, err := jwt.Sign(accountID, auth.TokenStaff, &changedAt)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := verifier.Verify(ctx, token); err != nil || got.ID != claims.ID {
		t.Fatalf("token sạch do API ký: Verify = %v, %v", got, err)
	}

	// Đăng xuất (API ghi blacklist jti) → gateway từ chối.
	if err := blacklist.Revoke(ctx, claims.ID, claims.ExpiresAt.Time); err != nil {
		t.Fatal(err)
	}
	if _, err := verifier.Verify(ctx, token); !errors.Is(err, authcontract.ErrTokenRevoked) {
		t.Fatalf("token đã đăng xuất: err = %v; muốn ErrTokenRevoked", err)
	}

	// Thu hồi theo tài khoản (đổi mật khẩu / khóa): token mang pwv cũ bị chặn, token ký sau với pwv mới vẫn qua.
	oldToken, _, err := jwt.Sign(accountID, auth.TokenStaff, &changedAt)
	if err != nil {
		t.Fatal(err)
	}
	newChangedAt := time.Now().Truncate(time.Microsecond)
	if err := blacklist.SetAccountCutoff(ctx, auth.TokenStaff, accountID, authcontract.PasswordVersion(&newChangedAt), time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := verifier.Verify(ctx, oldToken); !errors.Is(err, authcontract.ErrTokenRevoked) {
		t.Fatalf("token pwv cũ sau khi thu hồi tài khoản: err = %v; muốn ErrTokenRevoked", err)
	}
	newToken, _, err := jwt.Sign(accountID, auth.TokenStaff, &newChangedAt)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifier.Verify(ctx, newToken); err != nil {
		t.Fatalf("token ký sau lần thu hồi (pwv mới): err = %v", err)
	}
	// Mốc của tài khoản cán bộ không chặn công dân cùng id (hai bảng id riêng).
	citizenToken, _, err := jwt.Sign(accountID, auth.TokenCitizen, &changedAt)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifier.Verify(ctx, citizenToken); err != nil {
		t.Fatalf("công dân cùng id không bị mốc của cán bộ chặn: err = %v", err)
	}
}
