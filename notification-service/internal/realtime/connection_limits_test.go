package realtime

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/go-redis/redis_rate/v10"
)

func TestLimits_UnauthCaps(t *testing.T) {
	l := newLimits(Options{MaxUnauth: 3, MaxUnauthPerIP: 2}, nil)
	r1, ok1 := l.acquireUnauth("1.1.1.1")
	_, ok2 := l.acquireUnauth("1.1.1.1")
	if _, ok := l.acquireUnauth("1.1.1.1"); !ok1 || !ok2 || ok {
		t.Fatalf("giới hạn theo IP: %v %v %v", ok1, ok2, ok)
	}
	_, okOther := l.acquireUnauth("2.2.2.2")
	if _, ok := l.acquireUnauth("3.3.3.3"); !okOther || ok {
		t.Fatalf("giới hạn instance: okOther=%v, ok=%v", okOther, ok)
	}
	r1()
	r1() // release lần hai không trả thêm chỗ
	if _, ok := l.acquireUnauth("1.1.1.1"); !ok {
		t.Fatal("chỗ đã trả mà vẫn bị chặn")
	}
	if _, ok := l.acquireUnauth("1.1.1.1"); ok {
		t.Fatal("release hai lần đã trả thừa chỗ")
	}
}

func TestLimits_Defaults(t *testing.T) {
	l := newLimits(Options{}, nil)
	if l.maxUnauth != 1000 || l.maxPerIP != 20 || l.limit.Rate != 60 || l.limit.Burst != 20 {
		t.Fatalf("mặc định = %+v", l)
	}
}

func TestLimits_AllowUpgradeRedis(t *testing.T) {
	rdb, err := NewRedisClient(testRedisURLInternal())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdb.Close() })
	l := newLimits(Options{UpgradeLimit: redis_rate.Limit{Rate: 1, Burst: 3, Period: time.Minute}, RateKeyPrefix: "unit-" + time.Now().Format("150405.000000") + ":"},
		redis_rate.NewLimiter(rdb))
	for i := range 3 {
		if !l.allowUpgrade(context.Background(), "9.9.9.9") {
			t.Fatalf("upgrade %d bị chặn trong burst", i+1)
		}
	}
	if l.allowUpgrade(context.Background(), "9.9.9.9") {
		t.Fatal("upgrade vượt burst được qua")
	}
	if !l.allowUpgrade(context.Background(), "8.8.8.8") {
		t.Fatal("IP khác bị chặn theo IP của người khác")
	}
}

func TestClientIP(t *testing.T) {
	for in, want := range map[string]string{"127.0.0.1:5000": "127.0.0.1", "[::1]:5000": "::1", "weird": "weird"} {
		if got := clientIP(in); got != want {
			t.Errorf("clientIP(%q) = %q; muốn %q", in, got, want)
		}
	}
}

func testRedisURLInternal() string {
	if u := os.Getenv("TEST_REDIS_URL"); u != "" {
		return u
	}
	return "redis://localhost:6381/14"
}
