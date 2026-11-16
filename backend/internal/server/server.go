package server

import (
	"net"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/handlers"
	"github.com/awesome-academy/quoi_golang/backend/internal/ratelimit"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
)

type Deps struct {
	DB *gorm.DB
	// MaxUploadBytes là giới hạn một tệp; route upload dùng UploadLimits(MaxUploadBytes).
	MaxUploadBytes int64
	// Storage lưu tệp đính kèm hồ sơ; nil thì route nộp hồ sơ trả 503 (test không cần tệp có thể bỏ trống).
	Storage storage.Storage
	// Emails gửi email thông báo sau commit; nil thì không gửi. Bên tạo giữ lại để Wait() khi tắt server.
	Emails *services.NotificationEmailer
	// AccountEmails gửi email thông tin đăng nhập khi super admin tạo tài khoản; nil thì không gửi.
	AccountEmails *services.AccountEmailer
	// JWT ký / kiểm token đăng nhập; Blacklist giữ token đã đăng xuất (Redis).
	JWT       *auth.JWT
	Blacklist auth.TokenBlacklist
	// LoginThrottle đếm lần đăng nhập sai (Redis) cho cả công dân và cán bộ.
	LoginThrottle auth.LoginThrottle
	// CookieSecure bật cờ Secure cho cookie đăng nhập admin_token / citizen_token (chạy sau HTTPS).
	CookieSecure bool
	// UploadGuard giới hạn tần suất / số request upload đồng thời của công dân (nộp hồ sơ, nộp bổ sung); nil = không giới hạn.
	UploadGuard ratelimit.UploadGuard
	// DefaultUserPassword là mật khẩu gán cho tài khoản tạo bằng import CSV; trống hoặc yếu thì import tài khoản trả 503.
	DefaultUserPassword string
	// TrustedProxies là dải IP proxy được tin X-Forwarded-For; rỗng = IP kết nối trực tiếp (xem clientIPExtractor).
	TrustedProxies []*net.IPNet
}

func New(deps Deps) *echo.Echo {
	e := echo.NewWithConfig(echo.Config{
		HTTPErrorHandler: apperr.Handler,
		Binder:           &utf8JSONBinder{},
		IPExtractor:      clientIPExtractor(deps.TrustedProxies),
		// Mặc định mỗi Group có middleware tự đăng ký route 404 "/*" và group đăng ký sau ghi đè group trước: nhiều group
		// cùng tiền tố "/api/admin" (mỗi mức quyền một group) thì đường dẫn không tồn tại chạy middleware quyền của group
		// cuối và trả 403 thay vì 404. Tắt đi: route không tồn tại luôn 404, route thật vẫn qua đủ middleware của group.
		NoGroupAutoRegister404Routes: true,
	})
	e.Use(
		middleware.RequestID(),
		clientIPContext,
		requestLogger(),
		// Panic chỉ ghi stack của goroutine đang lỗi, gọn trong một dòng log.
		middleware.RecoverWithConfig(middleware.RecoverConfig{DisableStackAll: true}),
		// Áp cho mọi request, kể cả route không tồn tại; route upload nâng giới hạn bằng UploadLimits.
		RequestLimits(DefaultBodyLimit, DefaultReadTimeout),
	)

	e.GET("/docs", handlers.SwaggerUI)
	e.GET("/docs/swagger.json", handlers.SwaggerSpec)

	api := e.Group("/api")
	api.GET("/health", handlers.NewHealthHandler(deps.DB).Check)
	// Một ActivityLogService cho mọi module: phase nào có thao tác thay đổi dữ liệu thì truyền nó vào service của mình.
	activity := services.NewActivityLogService(repository.NewActivityLogRepository(deps.DB))
	registerClientRoutes(api, deps, activity)
	registerAdminRoutes(api, deps, activity)

	return e
}

// clientIPExtractor chọn IP client cho giới hạn đăng nhập sai. Không cấu hình proxy tin cậy thì dùng IP kết nối trực
// tiếp: X-Forwarded-For do client tự gửi được, và Next rewrites chuyển nguyên header này, nên tin nó là bị né giới hạn.
// Có cấu hình thì chỉ đọc X-Forwarded-For khi kết nối đến từ đúng các dải đó, lấy IP gần nhất không thuộc dải tin cậy.
// Chỉ đúng khi proxy ngoài cùng (nginx / LB trước Next) tự ghi IP thật vào X-Forwarded-For. Mặc định của Echo tin cả
// loopback / mạng nội bộ nên tắt hết, chỉ tin dải được khai báo.
func clientIPExtractor(trusted []*net.IPNet) echo.IPExtractor {
	if len(trusted) == 0 {
		return echo.ExtractIPDirect()
	}
	opts := []echo.TrustOption{echo.TrustLoopback(false), echo.TrustLinkLocal(false), echo.TrustPrivateNet(false)}
	for _, ipNet := range trusted {
		opts = append(opts, echo.TrustIPRange(ipNet))
	}
	return echo.ExtractIPFromXFFHeader(opts...)
}

// clientIPContext gắn IP client (chọn bởi clientIPExtractor) vào request context để service ghi activity log
// không phải nhận IP qua tham số.
func clientIPContext(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		r := c.Request()
		c.SetRequest(r.WithContext(auth.WithClientIP(r.Context(), c.RealIP())))
		return next(c)
	}
}
