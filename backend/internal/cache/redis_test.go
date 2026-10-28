package cache_test

import (
	"context"
	"net"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/cache"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestOpen_ConnectsAndPings(t *testing.T) {
	client, err := cache.Open(context.Background(), testutil.RedisURL())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = client.Close() }()
	if err := client.Set(context.Background(), "test:cache:open", "ok", 0).Err(); err != nil {
		t.Fatalf("SET sau Open: %v", err)
	}
}

func TestOpen_FailsFastOnBadConfig(t *testing.T) {
	cases := map[string]string{
		"URL sai định dạng":          "mysql://localhost:6381",
		"Redis không chạy ở cổng đó": "redis://127.0.0.1:1/0",
	}
	for name, url := range cases {
		if _, err := cache.Open(context.Background(), url); err == nil || !strings.Contains(strings.ToLower(err.Error()), "redis") {
			t.Errorf("%s (%s): err = %v, muốn lỗi nêu Redis", name, url, err)
		}
	}
}

// Lệnh Redis lỗi thì trả lỗi ngay, không thử lại: go-redis mặc định thử thêm tới 3 lần,
// Redis treo sẽ giữ request gấp nhiều lần timeout trước khi API trả 503.
func TestOpen_DoesNotRetryFailedCommands(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	var conns atomic.Int32
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			conns.Add(1)
			_ = c.Close() // đóng ngay: mọi lệnh trên kết nối này đều lỗi
		}
	}()

	if _, err := cache.Open(context.Background(), "redis://"+ln.Addr().String()+"/0"); err == nil {
		t.Fatal("Open phải lỗi khi Redis đóng kết nối")
	}
	if n := conns.Load(); n != 1 {
		t.Errorf("Open mở %d kết nối, muốn 1 (không thử lại)", n)
	}
}
