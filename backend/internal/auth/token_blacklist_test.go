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
