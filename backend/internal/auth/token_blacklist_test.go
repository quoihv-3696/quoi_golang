package auth_test

import (
	"context"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestRedisBlacklist_RevokeUntilTokenExpires(t *testing.T) {
	client := testutil.Redis(t)
	b := auth.NewRedisBlacklist(client)
	ctx := context.Background()
	jti := "test-" + t.Name() + time.Now().Format("150405.000000000")

	if revoked, err := b.IsRevoked(ctx, jti); err != nil || revoked {
		t.Fatalf("token chưa đăng xuất: revoked = %v, err = %v", revoked, err)
	}
	if err := b.Revoke(ctx, jti, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if revoked, err := b.IsRevoked(ctx, jti); err != nil || !revoked {
		t.Fatalf("token đã đăng xuất: revoked = %v, err = %v", revoked, err)
	}
	if ttl := client.TTL(ctx, "auth:revoked:"+jti).Val(); ttl <= 59*time.Minute || ttl > time.Hour {
		t.Errorf("TTL key = %v, muốn bằng thời gian còn lại của token (~1h)", ttl)
	}

	// Token đã hết hạn thì không cần giữ key.
	if err := b.Revoke(ctx, jti+"-old", time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if n := client.Exists(ctx, "auth:revoked:"+jti+"-old").Val(); n != 0 {
		t.Error("token đã hết hạn không được lưu vào blacklist")
	}
}

func TestRedisBlacklist_ReportsRedisErrors(t *testing.T) {
	b := auth.NewRedisBlacklist(redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 200 * time.Millisecond}))
	if _, err := b.IsRevoked(context.Background(), "x"); err == nil {
		t.Error("Redis không chạy: IsRevoked phải trả lỗi để API báo 503, không được coi là chưa đăng xuất")
	}
	if err := b.Revoke(context.Background(), "x", time.Now().Add(time.Hour)); err == nil {
		t.Error("Redis không chạy: Revoke phải trả lỗi")
	}
}

func TestRedisBlacklist_SetAccountCutoff(t *testing.T) {
	client := testutil.Redis(t)
	b := auth.NewRedisBlacklist(client)
	ctx := context.Background()
	const id = 987654321 // id không trùng tài khoản thật của test khác
	key := auth.AccountCutoffKey(auth.TokenStaff, id)
	t.Cleanup(func() { client.Del(ctx, key) })

	if err := b.SetAccountCutoff(ctx, auth.TokenStaff, id, 1_700_000_000_123_456, 15*time.Minute); err != nil {
		t.Fatal(err)
	}
	if key != "auth:revoked-acct:staff:987654321" {
		t.Errorf("key = %q", key)
	}
	if got := client.Get(ctx, key).Val(); got != "1700000000123456" {
		t.Errorf("giá trị = %q, muốn mốc micro giây", got)
	}
	if ttl := client.TTL(ctx, key).Val(); ttl <= 14*time.Minute || ttl > 15*time.Minute {
		t.Errorf("TTL = %v, muốn ~15m (= ACCESS_TOKEN_TTL)", ttl)
	}
}

// Mốc chỉ tăng: ghi 200 rồi 100 vẫn là 200; ghi 300 thì lên 300 và TTL được đặt lại.
func TestRedisBlacklist_SetAccountCutoffOnlyRaises(t *testing.T) {
	client := testutil.Redis(t)
	b := auth.NewRedisBlacklist(client)
	ctx := context.Background()
	const id = 987654322
	key := auth.AccountCutoffKey(auth.TokenCitizen, id)
	t.Cleanup(func() { client.Del(ctx, key) })

	for _, step := range []struct {
		write int64
		want  string
	}{{200, "200"}, {100, "200"}, {200, "200"}, {300, "300"}} {
		if err := b.SetAccountCutoff(ctx, auth.TokenCitizen, id, step.write, 15*time.Minute); err != nil {
			t.Fatal(err)
		}
		if got := client.Get(ctx, key).Val(); got != step.want {
			t.Fatalf("sau khi ghi %d: giá trị = %q, muốn %q", step.write, got, step.want)
		}
	}
	if ttl := client.TTL(ctx, key).Val(); ttl <= 14*time.Minute || ttl > 15*time.Minute {
		t.Errorf("TTL = %v, muốn ~15m", ttl)
	}
}
