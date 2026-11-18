package cache_test

import (
	"bytes"
	"log/slog"
	"net"
	"sync"
	"testing"

	"github.com/redis/go-redis/v9"

	"github.com/awesome-academy/quoi_golang/backend/internal/cache"
)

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
