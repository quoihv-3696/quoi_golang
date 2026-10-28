package cache_test

import (
	"context"
	"strings"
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
