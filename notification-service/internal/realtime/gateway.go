package realtime

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"github.com/go-redis/redis_rate/v10"
	"github.com/labstack/echo/v5"
	"github.com/redis/go-redis/v9"

	"github.com/awesome-academy/quoi_golang/events/authcontract"
)

const (
	defaultAuthTimeout  = 5 * time.Second
	defaultPingInterval = 30 * time.Second
	defaultPongTimeout  = 10 * time.Second
	defaultWriteTimeout = 10 * time.Second
	verifyTimeout       = 5 * time.Second
	readLimit           = 4 << 10 // 4KB: message hợp lệ duy nhất của client là {"type":"auth","token":...}
)

// TokenVerifier kiểm access token (authcontract.Verifier).
type TokenVerifier interface {
	Verify(ctx context.Context, token string) (*authcontract.Claims, error)
}

// Options cấu hình Gateway; trường zero dùng mặc định (các trường thời gian / giới hạn chỉ test đổi).
type Options struct {
	Hub            *Hub
	Verifier       TokenVerifier
	AllowedOrigins []string      // đã qua ParseAllowedOrigins
	Redis          *redis.Client // giới hạn upgrade; nil: bỏ giới hạn tốc độ

	MaxUnauth      int
	MaxUnauthPerIP int
	UpgradeLimit   redis_rate.Limit
	RateKeyPrefix  string // thêm vào key bucket upgrade (test tách bucket)

	AuthTimeout, PingInterval, PongTimeout, WriteTimeout time.Duration
}

// Gateway là handler GET /ws.
type Gateway struct {
	o      Options
	limits *limits
}

func NewGateway(o Options) *Gateway {
	for p, d := range map[*time.Duration]time.Duration{&o.AuthTimeout: defaultAuthTimeout, &o.PingInterval: defaultPingInterval,
		&o.PongTimeout: defaultPongTimeout, &o.WriteTimeout: defaultWriteTimeout} {
		if *p <= 0 {
			*p = d
		}
	}
	var limiter *redis_rate.Limiter
	if o.Redis != nil {
		limiter = redis_rate.NewLimiter(o.Redis)
	}
	return &Gateway{o: o, limits: newLimits(o, limiter)}
}

// Handle nâng cấp request thành WebSocket. Thứ tự: Origin (403) → giới hạn upgrade (429) → Accept → giới hạn socket chưa
// auth (đóng 1013) → xác thực trong AuthTimeout → phiên (session). Đăng ký với Echo KHÔNG qua middleware bọc
// ResponseWriter (Accept cần hijack).
func (g *Gateway) Handle(c *echo.Context) error {
	r := c.Request()
	if !originAllowed(r, g.o.AllowedOrigins) {
		return c.String(http.StatusForbidden, "origin không được phép")
	}
	ip := clientIP(r.RemoteAddr)
	if !g.limits.allowUpgrade(r.Context(), ip) {
		return c.String(http.StatusTooManyRequests, "quá nhiều kết nối, thử lại sau")
	}
	release, slotOK := g.limits.acquireUnauth(ip)
	defer release()
	// Origin đã kiểm ở trên (full match theo danh sách); InsecureSkipVerify chỉ tắt phép kiểm Origin-so-với-Host mặc
	// định của thư viện (sai với frontend khác cổng), không tắt gì khác.
	conn, err := websocket.Accept(c.Response(), r, &websocket.AcceptOptions{
		InsecureSkipVerify: true, CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return nil // Accept đã tự trả phản hồi lỗi
	}
	defer func() { _ = conn.CloseNow() }()
	if !slotOK {
		_ = conn.Close(websocket.StatusTryAgainLater, "quá nhiều kết nối chưa xác thực")
		return nil
	}
	conn.SetReadLimit(readLimit)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	claims, ok := g.authenticate(ctx, conn)
	release() // đã xác thực xong (hoặc bị đóng): trả chỗ socket chưa auth
	if !ok {
		return nil
	}
	g.session(ctx, conn, claims)
	slog.DebugContext(ctx, "ws: đóng kết nối", slog.String("account", claims.Subject))
	return nil
}
