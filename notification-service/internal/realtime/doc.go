// Package realtime là gateway WebSocket của notification-service: đẩy sự kiện tới trình duyệt (chuông thông báo, đóng
// phiên bị thu hồi) mà không để client poll. Giao thức (JSON text, mọi message ≤ 4KB):
//
//	C→S {"type":"auth","token":"<access JWT>"}   đúng 1 lần, trong 5s sau khi mở
//	S→C {"type":"auth_ok","expires_at":"<RFC3339 UTC>"}
//	S→C {"type":"notification.created","data":{"notification_id":123,"application_id":9}}
//	S→C {"type":"resync"}                         client nên tải lại dữ liệu (đã có thể lỡ event)
//
// Mã đóng: 1008 auth thiếu / sai / bị thu hồi, message sau auth · 4001 token hết hạn · 4003 phiên bị thu hồi · 1011 lỗi
// nội bộ (Redis) · 1013 vượt giới hạn kết nối · 1001 server tắt. Trước khi nâng cấp: Origin không khớp → HTTP 403, vượt
// giới hạn upgrade → HTTP 429.
//
// Thành phần: Gateway (handler GET /ws, giới hạn, xác thực), Hub (socket đã xác thực theo tài khoản), PushConsumer (nhận
// event từ RabbitMQ qua queue riêng mỗi instance rồi đưa vào Hub). Event chỉ-push là best-effort: không ai online thì bỏ,
// client lấy lại dữ liệu qua REST khi nhận resync hoặc nối lại.
package realtime
