package server

import (
	"net/http"
	"time"
)

// ConfigureHTTP đặt timeout cho http.Server (gọi trong echo.StartConfig.BeforeServeFunc).
func ConfigureHTTP(s *http.Server) {
	// Echo mặc định ReadTimeout 30s cho cả request, đủ để cắt ngang upload lớn trên mạng chậm.
	// Bỏ hạn chung; hạn gửi body do RequestLimits / UploadLimits đặt cho từng request.
	s.ReadTimeout = 0
	// Vẫn chặn client gửi header nhỏ giọt để giữ kết nối (slowloris).
	s.ReadHeaderTimeout = 10 * time.Second
	s.IdleTimeout = 2 * time.Minute
}
