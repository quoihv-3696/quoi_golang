package server_test

import (
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/server"
)

// Echo đặt ReadTimeout 30s mặc định; server phải bỏ hạn chung đó (upload lớn cần lâu) nhưng giữ hạn đọc header.
func TestConfigureHTTP_DisablesReadTimeoutKeepsHeaderTimeout(t *testing.T) {
	s := &http.Server{ReadTimeout: 30 * 1e9}
	server.ConfigureHTTP(s)
	if s.ReadTimeout != 0 {
		t.Errorf("ReadTimeout = %v, muốn 0 (hạn gửi body đặt theo request trong RequestLimits)", s.ReadTimeout)
	}
	if s.ReadHeaderTimeout <= 0 || s.IdleTimeout <= 0 {
		t.Errorf("ReadHeaderTimeout = %v, IdleTimeout = %v; muốn > 0 để chặn slowloris / kết nối treo", s.ReadHeaderTimeout, s.IdleTimeout)
	}
}
