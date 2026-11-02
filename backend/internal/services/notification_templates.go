package services

import (
	"fmt"
	"time"
)

// notificationTimeLayout là định dạng lúc nộp trong thông báo: dd/MM/yyyy HH:mm giờ Việt Nam.
const notificationTimeLayout = "02/01/2006 15:04"

// receivedNotice là tiêu đề và nội dung thông báo "hồ sơ đã được tiếp nhận" gửi công dân ngay khi nộp.
func receivedNotice(serviceName, code string, submittedAt time.Time) (title, body string) {
	title = "Hồ sơ " + code + " đã được tiếp nhận"
	body = fmt.Sprintf("Hồ sơ %s của bạn đã được tiếp nhận lúc %s với mã hồ sơ %s. "+
		"Bạn có thể theo dõi tiến độ xử lý hồ sơ trên cổng dịch vụ công.",
		serviceName, submittedAt.In(vietnamTime).Format(notificationTimeLayout), code)
	return title, body
}
