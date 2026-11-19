package auth

import "context"

// Thông tin của request đặt vào context.Context để tầng service đọc được (service không nhận echo.Context).

type requestContextKey int

const (
	actorContextKey requestContextKey = iota
	clientIPContextKey
	userAgentContextKey
	requestIDContextKey
)

// WithActor gắn tài khoản đang thao tác vào ctx; middleware xác thực gọi qua SetActor.
func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, actorContextKey, a)
}

// ActorFromContext lấy tài khoản đang thao tác; false khi request chưa qua middleware xác thực (vd. đăng nhập).
func ActorFromContext(ctx context.Context) (Actor, bool) {
	a, ok := ctx.Value(actorContextKey).(Actor)
	return a, ok
}

// WithClientIP gắn IP client (đã chọn theo cấu hình proxy tin cậy) vào ctx.
func WithClientIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, clientIPContextKey, ip)
}

// ClientIP lấy IP client của request; rỗng khi ctx không đi qua middleware của server (vd. job nền, test service).
func ClientIP(ctx context.Context) string {
	ip, _ := ctx.Value(clientIPContextKey).(string)
	return ip
}

// WithUserAgent gắn User-Agent của client vào ctx để service ghi vào refresh token (nhận diện thiết bị khi điều tra).
func WithUserAgent(ctx context.Context, ua string) context.Context {
	return context.WithValue(ctx, userAgentContextKey, ua)
}

// UserAgent lấy User-Agent của request; rỗng khi ctx không đi qua middleware của server.
func UserAgent(ctx context.Context) string {
	ua, _ := ctx.Value(userAgentContextKey).(string)
	return ua
}

// WithRequestID gắn request id (X-Request-Id) vào ctx để service ghi vào outbox, nối event với request gốc.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDContextKey, id)
}

// RequestID lấy request id; rỗng khi ctx không đi qua middleware của server.
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDContextKey).(string)
	return id
}
