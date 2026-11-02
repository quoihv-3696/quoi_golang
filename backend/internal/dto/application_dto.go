package dto

import "time"

// MaxApplicationFiles là số tệp tối đa trong một lần nộp / bổ sung hồ sơ, cũng là số ô tệp file_1..file_N của form nộp.
// Là nguồn duy nhất: server.UploadLimits tính giới hạn body và handler kiểm tên ô theo hằng này. Đổi giá trị thì sửa thêm
// các dòng @Param file_N của ApplicationSubmitHandler.Submit (test so swagger với hằng này) và MAX_APPLICATION_FILES ở
// frontend.
const MaxApplicationFiles = 10

// SubmitApplicationResponse là kết quả nộp hồ sơ: mã hồ sơ để công dân tra cứu.
type SubmitApplicationResponse struct {
	ID          uint      `json:"id" example:"42"`
	Code        string    `json:"code" example:"HS-20261102-000042"`
	Status      string    `json:"status" example:"received"`
	StatusName  string    `json:"status_name" example:"Đã tiếp nhận"`
	SubmittedAt time.Time `json:"submitted_at"`
}
