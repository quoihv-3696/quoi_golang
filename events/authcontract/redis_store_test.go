package authcontract_test

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/awesome-academy/quoi_golang/events/authcontract"
)

// testRedis nối Redis test (TEST_REDIS_URL, mặc định DB 14 của docker-compose: dev dùng 0, test backend dùng 15).
func testRedis(t *testing.T) *redis.Client {
	t.Helper()
	url := os.Getenv("TEST_REDIS_URL")
	if url == "" {
		url = "redis://localhost:6381/14"
	}
	opts, err := redis.ParseURL(url)
	if err != nil {
		t.Fatal(err)
	}
	client := redis.NewClient(opts)
	if err := client.Ping(context.Background()).Err(); err != nil {
		t.Fatalf("nối Redis test: %v (đã chạy `make up` chưa?)", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

// Store đọc đúng key do API ghi (keys.go): jti đăng xuất, mốc thu hồi theo tài khoản, và báo lỗi khi giá trị hỏng /
// Redis sập thay vì coi như "không thu hồi".
func TestRedisRevocationStore(t *testing.T) {
	ctx := context.Background()
	client := testRedis(t)
	store := authcontract.NewRedisRevocationStore(client)
	suffix := strconv.FormatInt(time.Now().UnixNano(), 10)
	jti := "test-jti-" + suffix
	id := uint(time.Now().UnixNano()%1_000_000_000) + 1
	t.Cleanup(func() {
		client.Del(ctx, authcontract.RevokedTokenKey(jti), authcontract.RevokedAccountKey(authcontract.TokenStaff, id))
	})

	if revoked, err := store.IsRevoked(ctx, jti); err != nil || revoked {
		t.Fatalf("jti chưa đăng xuất: %v, %v", revoked, err)
	}
	client.Set(ctx, authcontract.RevokedTokenKey(jti), 1, time.Minute)
	if revoked, err := store.IsRevoked(ctx, jti); err != nil || !revoked {
		t.Fatalf("jti đã đăng xuất: %v, %v", revoked, err)
	}

	if _, ok, err := store.AccountCutoff(ctx, authcontract.TokenStaff, id); err != nil || ok {
		t.Fatalf("chưa có mốc: ok = %v, err = %v", ok, err)
	}
	key := authcontract.RevokedAccountKey(authcontract.TokenStaff, id)
	client.Set(ctx, key, "1763451000123456", time.Minute)
	if cutoff, ok, err := store.AccountCutoff(ctx, authcontract.TokenStaff, id); err != nil || !ok || cutoff != 1763451000123456 {
		t.Fatalf("mốc = %d, %v, %v", cutoff, ok, err)
	}
	if _, ok, _ := store.AccountCutoff(ctx, authcontract.TokenCitizen, id); ok {
		t.Fatal("mốc của cán bộ không được áp cho công dân cùng id")
	}
	client.Set(ctx, key, "không-phải-số", time.Minute)
	if _, _, err := store.AccountCutoff(ctx, authcontract.TokenStaff, id); err == nil {
		t.Fatal("mốc hỏng phải báo lỗi, không được coi như không thu hồi")
	}

	_ = client.Close()
	if _, err := store.IsRevoked(ctx, jti); err == nil {
		t.Fatal("Redis đóng: IsRevoked phải trả lỗi")
	}
	if _, _, err := store.AccountCutoff(ctx, authcontract.TokenStaff, id); err == nil {
		t.Fatal("Redis đóng: AccountCutoff phải trả lỗi")
	}
}
