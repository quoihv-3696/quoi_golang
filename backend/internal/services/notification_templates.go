package services

import (
	"fmt"
	"strings"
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

// supplementRequiredNotice là thông báo "cần bổ sung hồ sơ" kèm ghi chú của cán bộ (phase 16 gọi khi trả hồ sơ).
func supplementRequiredNotice(serviceName, code, note string) (title, body string) {
	title = "Hồ sơ " + code + " cần bổ sung"
	body = fmt.Sprintf("Hồ sơ %s của bạn (mã hồ sơ %s) cần bổ sung thông tin.%s "+
		"Vui lòng đăng nhập cổng dịch vụ công để bổ sung hồ sơ.", serviceName, code, noteSentence("Ghi chú của cán bộ", note))
	return title, body
}

// approvedNotice là thông báo "hồ sơ đã được duyệt" kèm ghi chú kết quả của cán bộ.
func approvedNotice(serviceName, code, resultNote string) (title, body string) {
	title = "Hồ sơ " + code + " đã được duyệt"
	body = fmt.Sprintf("Hồ sơ %s của bạn (mã hồ sơ %s) đã được duyệt.%s "+
		"Bạn có thể xem chi tiết kết quả trên cổng dịch vụ công.", serviceName, code, noteSentence("Ghi chú kết quả", resultNote))
	return title, body
}

// rejectedNotice là thông báo "hồ sơ bị từ chối" kèm lý do của cán bộ.
func rejectedNotice(serviceName, code, reason string) (title, body string) {
	title = "Hồ sơ " + code + " bị từ chối"
	body = fmt.Sprintf("Hồ sơ %s của bạn (mã hồ sơ %s) đã bị từ chối.%s "+
		"Bạn có thể nộp lại hồ sơ mới trên cổng dịch vụ công.", serviceName, code, noteSentence("Lý do", reason))
	return title, body
}

// noteSentence là câu " <nhãn>: <nội dung>." chèn vào thông báo; ghi chú rỗng thì bỏ hẳn câu (không để "Lý do: .").
// Dấu chấm cuối không lặp khi cán bộ đã tự gõ dấu kết câu.
func noteSentence(label, note string) string {
	note = strings.TrimSpace(note)
	if note == "" {
		return ""
	}
	if !strings.HasSuffix(note, ".") && !strings.HasSuffix(note, "!") && !strings.HasSuffix(note, "?") {
		note += "."
	}
	return " " + label + ": " + note
}
