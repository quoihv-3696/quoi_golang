package cache_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/redis/go-redis/v9"

	"github.com/awesome-academy/quoi_golang/backend/internal/cache"
)

// errOOM là lỗi Redis đầy (noeviction) trả cho lệnh denyoom như INCR / SET.
var errOOM = errors.New("OOM command not allowed when used memory > 'maxmemory'")

// failIncr là hook go-redis làm các lệnh INCR đầu tiên lần lượt lỗi theo errs (vd. errOOM, context.DeadlineExceeded);
// lệnh khác chạy thật, như Redis đầy vẫn nhận GET / SCAN / UNLINK. Không hạ maxmemory của Redis test vì nó dùng chung
// với các package test khác đang chạy song song.
type failIncr struct {
	errs  []error
	calls atomic.Int32
}

func (h *failIncr) DialHook(next redis.DialHook) redis.DialHook { return next }

func (h *failIncr) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}

func (h *failIncr) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		if cmd.Name() == "incr" {
			if i := int(h.calls.Add(1)) - 1; i < len(h.errs) {
				cmd.SetErr(h.errs[i])
				return h.errs[i]
			}
		}
		return next(ctx, cmd)
	}
}

// hungRedis trả client (dựng như production bằng cache.NewClient) nối tới một listener nhận kết nối nhưng không bao giờ
// trả lời: mô phỏng Redis treo.
func hungRedis(t *testing.T) *redis.Client {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var conns []net.Conn
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, conn)
			mu.Unlock()
		}
	}()
	rdb, err := cache.NewClient("redis://" + ln.Addr().String() + "/0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = rdb.Close()
		_ = ln.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			_ = c.Close()
		}
	})
	return rdb
}

// captureLogs chuyển slog mặc định sang buffer tới hết test.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}
