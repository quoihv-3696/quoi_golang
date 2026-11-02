package services

import "time"

// SetSubmitTxTimeout rút ngắn hạn transaction nộp hồ sơ để test không phải chờ submitTxTimeout.
func SetSubmitTxTimeout(s *ApplicationSubmitService, d time.Duration) {
	s.txTimeout = d
}
