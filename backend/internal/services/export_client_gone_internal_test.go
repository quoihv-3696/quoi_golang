package services

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"
	"testing"
)

// clientGone phân biệt client tự hủy / đóng kết nối (không ghi ERROR) với lỗi thật của server khi export dừng giữa chừng.
func TestClientGone(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"context hủy", fmt.Errorf("đọc lô: %w", context.Canceled), true},
		{"broken pipe", &net.OpError{Op: "write", Err: os.NewSyscallError("write", syscall.EPIPE)}, true},
		{"connection reset", &net.OpError{Op: "write", Err: os.NewSyscallError("write", syscall.ECONNRESET)}, true},
		{"lỗi DB", errors.New("đọc lô sau id 500: conn closed"), false},
		{"hết hạn", context.DeadlineExceeded, false},
	}
	for _, tc := range cases {
		if got := clientGone(tc.err); got != tc.want {
			t.Errorf("%s: clientGone = %v; muốn %v", tc.name, got, tc.want)
		}
	}
}
