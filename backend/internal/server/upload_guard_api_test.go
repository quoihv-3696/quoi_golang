package server_test

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/awesome-academy/quoi_golang/backend/internal/ratelimit"
	"github.com/awesome-academy/quoi_golang/backend/internal/server"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// guardRedis mở Redis test ở DB 13 (không đụng DB 0 của dev).
func guardRedis(t *testing.T) *redis.Client {
	t.Helper()
	opts, err := redis.ParseURL(testutil.RedisURL())
	if err != nil {
		t.Fatal(err)
	}
	opts.DB = 13
	rdb := redis.NewClient(opts)
	t.Cleanup(func() { _ = rdb.Close() })
	return rdb
}

// newGuardedAPI dựng submitAPI có UploadGuard Redis thật; khóa của công dân bị xóa trước và sau test vì id công dân
// (serial) lặp lại giữa các lần chạy mà bộ đếm sống 10 phút.
func newGuardedAPI(t *testing.T) (submitAPI, ratelimit.UploadGuard) {
	t.Helper()
	rdb := guardRedis(t)
	guard := ratelimit.NewRedisUploadGuard(rdb)
	a := newSubmitAPI(t, 1<<20, func(d *server.Deps) { d.UploadGuard = guard })
	keys := []string{"upload:active:" + itoa(a.citizen), "upload:count:" + itoa(a.citizen)}
	clean := func() { rdb.Del(context.Background(), keys...) }
	clean()
	t.Cleanup(func() {
		c := redis.NewClient(rdb.Options())
		defer func() { _ = c.Close() }()
		c.Del(context.Background(), keys...)
	})
	return a, guard
}

func TestUploadGuardAPI_BusyGets429WithRetryAfter5(t *testing.T) {
	a, guard := newGuardedAPI(t)
	release, wait, err := guard.Acquire(context.Background(), a.citizen)
	if err != nil || wait != 0 {
		t.Fatalf("giữ suất: %v %v", wait, err)
	}
	res := a.post(t, a.values(apiFormData), twoFiles()...)
	if res.Status != http.StatusTooManyRequests || res.Header.Get("Retry-After") != "5" {
		t.Fatalf("nộp khi đang bận: %d Retry-After=%q %s", res.Status, res.Header.Get("Retry-After"), res.Body)
	}
	if n := a.applications(t); n != 0 || a.storedFiles(t) != 0 {
		t.Errorf("request bị chặn vẫn tạo %d hồ sơ, %d tệp", n, a.storedFiles(t))
	}
	// Route nộp bổ sung cũng bị chặn, trước cả khi kiểm hồ sơ.
	sup := testutil.Do(t, a.e, http.MethodPost, myAppsPath+"/HS-20260101-000001/supplements", testutil.WithBearer(a.token),
		testutil.WithMultipart(t, nil, supplementFile()))
	if sup.Status != http.StatusTooManyRequests || sup.Header.Get("Retry-After") != "5" {
		t.Errorf("nộp bổ sung khi đang bận: %d %s", sup.Status, sup.Body)
	}
	release()
	if res := a.post(t, a.values(apiFormData), twoFiles()...); res.Status != http.StatusCreated {
		t.Errorf("sau khi nhả suất: %d %s", res.Status, res.Body)
	}
}

// 10 request đầu qua guard (dù bị 422), request thứ 11 trong cửa sổ bị 429 với Retry-After xấp xỉ 10 phút.
func TestUploadGuardAPI_11thRequestGets429(t *testing.T) {
	a, _ := newGuardedAPI(t)
	for i := 1; i <= ratelimit.UploadMaxPerWindow; i++ {
		if res := a.post(t, a.values("")); res.Status != http.StatusUnprocessableEntity {
			t.Fatalf("request %d: %d %s; muốn 422 (qua guard)", i, res.Status, res.Body)
		}
	}
	res := a.post(t, a.values(""))
	secs, _ := strconv.Atoi(res.Header.Get("Retry-After"))
	if res.Status != http.StatusTooManyRequests || secs < 590 || secs > 600 {
		t.Errorf("request 11: %d Retry-After=%q %s", res.Status, res.Header.Get("Retry-After"), res.Body)
	}
}

// Redis lỗi: 503, không bỏ qua giới hạn.
func TestUploadGuardAPI_RedisDownGets503(t *testing.T) {
	dead := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 200 * time.Millisecond, MaxRetries: -1})
	t.Cleanup(func() { _ = dead.Close() })
	a := newSubmitAPI(t, 1<<20, func(d *server.Deps) { d.UploadGuard = ratelimit.NewRedisUploadGuard(dead) })
	res := a.post(t, a.values(apiFormData), twoFiles()...)
	if res.Status != http.StatusServiceUnavailable || a.applications(t) != 0 {
		t.Errorf("Redis lỗi: %d %s", res.Status, res.Body)
	}
}
