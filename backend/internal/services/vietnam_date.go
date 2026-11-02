package services

import (
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// vietnamTime là giờ Việt Nam (UTC+7). Ngày người dùng nhập (YYYY-MM-DD) để lọc / xóa được hiểu theo múi giờ này, nên
// kết quả không phụ thuộc TZ của máy chủ hay CI (chạy UTC).
var vietnamTime = models.VietnamTime

// displayDateLayout là định dạng ngày trong mô tả hiển thị cho người dùng.
const displayDateLayout = "02/01/2006"

// parseVietnamDate đọc YYYY-MM-DD thành 00:00 giờ Việt Nam của ngày đó.
func parseVietnamDate(s string) (time.Time, bool) {
	d, err := time.ParseInLocation(dto.DateLayout, s, vietnamTime)
	return d, err == nil
}

// vietnamToday là 00:00 giờ Việt Nam của ngày chứa thời điểm now.
func vietnamToday(now time.Time) time.Time {
	y, m, d := now.In(vietnamTime).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, vietnamTime)
}
