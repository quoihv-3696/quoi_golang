package services

import "time"

// SetSubmitTxTimeout rút ngắn hạn transaction nộp hồ sơ để test không phải chờ submitTxTimeout.
func SetSubmitTxTimeout(s *ApplicationSubmitService, d time.Duration) {
	s.txTimeout = d
}

// Mở luật của hồ sơ công dân cho test: lọc dòng thời gian (kể cả thao tác chưa có trong enum) và kiểm người nộp bổ
// sung theo người gọi, không theo chủ ghi trên hồ sơ.
var (
	CitizenTimeline   = citizenTimeline
	SupplementAllowed = supplementAllowed
)

// CatalogListKey mở bộ dựng key trang danh mục để test danh sách page / size được cache.
var CatalogListKey = catalogListKey

// SetWorkflowTxTimeout rút ngắn hạn transaction xử lý hồ sơ để test không phải chờ submitTxTimeout.
func SetWorkflowTxTimeout(s *ApplicationWorkflowService, d time.Duration) {
	s.txTimeout = d
}

// SetRefreshSessionClock thay đồng hồ của RefreshSessionService để test hạn token / dọn family mà không phải chờ.
func SetRefreshSessionClock(s *RefreshSessionService, now func() time.Time) {
	s.now = now
}
