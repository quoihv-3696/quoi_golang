package main

import (
	"testing"

	"github.com/awesome-academy/quoi_golang/notification-service/internal/config"
)

// Mỗi worker giữ một kết nối suốt lúc gửi SMTP: pool phải dư 2 kết nối cho /health, janitor và ghi dòng "dead".
func TestRequiredPoolConns_WorkersPlusHeadroom(t *testing.T) {
	for workers, want := range map[int]int32{1: 3, 4: 6, 32: 34} {
		if got := requiredPoolConns(config.Config{EmailWorkers: workers}); got != want {
			t.Errorf("workers=%d: requiredPoolConns = %d; muốn %d", workers, got, want)
		}
	}
}
