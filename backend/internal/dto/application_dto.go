package dto

import "time"

// MaxApplicationFiles là số ô tệp file_1..file_N của form nộp hồ sơ (khớp server.MaxFilesPerRequest).
const MaxApplicationFiles = 10

// SubmitApplicationResponse là kết quả nộp hồ sơ: mã hồ sơ để công dân tra cứu.
type SubmitApplicationResponse struct {
	ID          uint      `json:"id" example:"42"`
	Code        string    `json:"code" example:"HS-20261102-000042"`
	Status      string    `json:"status" example:"received"`
	StatusName  string    `json:"status_name" example:"Đã tiếp nhận"`
	SubmittedAt time.Time `json:"submitted_at"`
}
