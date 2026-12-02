package server

import (
	"context"
	"fmt"
	"net"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/cache"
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
	// Emails dựng khối email của event notification.created (notification-service gửi email thật); nil thì dùng bộ dựng
	// với APP_BASE_URL rỗng (link tương đối, chỉ dành cho test).
	Emails *services.EmailBlockBuilder
	// AccountEmails gửi email thông tin đăng nhập khi super admin tạo tài khoản; nil thì không gửi.
	AccountEmails *services.AccountEmailer
	// JWT ký / kiểm access token (Ed25519); Blacklist giữ token đã đăng xuất (Redis). Blacklist cũng implement
	// auth.AccountCutoffStore (RedisBlacklist) thì mốc thu hồi theo tài khoản được ghi lên Redis cho gateway.
	JWT       *auth.JWT
	Blacklist auth.TokenBlacklist
	// RefreshTokenTTL / RefreshFamilyMaxAge: hạn một refresh token và tuổi tối đa của chuỗi xoay kể từ lúc đăng nhập;
	// 0 = mặc định (auth.DefaultRefreshTTL, auth.DefaultRefreshFamilyAge).
	RefreshTokenTTL     time.Duration
	RefreshFamilyMaxAge time.Duration
	// AllowedOrigins là các origin được gọi /refresh và /logout từ trình duyệt (APP_ALLOWED_ORIGINS); rỗng thì mọi
	// request trình duyệt mang header Origin đều bị chặn ở hai route đó.
	AllowedOrigins []string
	// LoginThrottle đếm lần đăng nhập sai (Redis) cho cả công dân và cán bộ.
	LoginThrottle auth.LoginThrottle
	// CookieSecure bật cờ Secure cho cookie phiên citizen_refresh / admin_refresh / admin_signed_in (chạy sau HTTPS).
	CookieSecure bool
	// UploadGuard giới hạn tần suất / số request upload đồng thời của công dân (nộp hồ sơ, nộp bổ sung); nil = không giới hạn.
	UploadGuard ratelimit.UploadGuard
	// RateLimiter đếm rate limit của route xác thực (login, register, refresh) theo RatePolicies; nil = không giới hạn.
	// RatePolicies để trống thì dùng profile standard.
	RateLimiter  ratelimit.Limiter
	RatePolicies ratelimit.PolicySet
	// CatalogCache cache danh mục công khai (service-categories, services) trên Redis; admin sửa nhóm / dịch vụ / phòng
	// ban thì invalidate. nil = không cache.
	CatalogCache *cache.VersionedCache
	// DefaultUserPassword là mật khẩu gán cho tài khoản tạo bằng import CSV; trống hoặc yếu thì import tài khoản trả 503.
	DefaultUserPassword string
	// TrustedProxies là dải IP proxy được tin X-Forwarded-For; rỗng = IP kết nối trực tiếp (xem clientIPExtractor).
	TrustedProxies []*net.IPNet
}

func New(deps Deps) *echo.Echo {
	// Danh mục có thể đã đổi từ lần chạy trước (seed, migrate, sửa thẳng DB): bỏ cache danh mục cũ khi khởi động.
	deps.CatalogCache.Invalidate(context.Background())
	if deps.RatePolicies == (ratelimit.PolicySet{}) {
		deps.RatePolicies = ratelimit.Policies(ratelimit.ProfileStandard)
	}
	if deps.Emails == nil {
		deps.Emails = services.NewEmailBlockBuilder("")
	}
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
		sanitizeRequestID,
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
	sessions := newSessionServices(deps, activity)
	registerClientRoutes(api, deps, activity, sessions)
	registerAdminRoutes(api, deps, activity, sessions)

	return e
}

// sessionServices là phiên đăng nhập dùng chung cho route công dân, cán bộ và quản lý tài khoản.
type sessionServices struct {
	sessions *services.RefreshSessionService
	revoker  *services.AccountSessionRevoker
}

// newSessionServices dựng dịch vụ phiên từ Deps. Cấu hình sai (vd. thiếu JWT) là lỗi lập trình nên dừng ngay lúc dựng
// server thay vì để từng request lỗi.
func newSessionServices(deps Deps, activity *services.ActivityLogService) sessionServices {
	tokens := repository.NewRefreshTokenRepository(deps.DB)
	cutoffs, _ := deps.Blacklist.(auth.AccountCutoffStore) // không có (test không Redis) thì bỏ bước ghi mốc
	accessTTL := auth.DefaultAccessTTL
	if deps.JWT != nil { // test dựng server chỉ để thử route không cần đăng nhập thì không có JWT
		accessTTL = deps.JWT.TTL()
	}
	revoker := services.NewAccountSessionRevoker(tokens, repository.NewOutboxRepository(deps.DB), cutoffs, accessTTL)
	refreshTTL, familyAge := deps.RefreshTokenTTL, deps.RefreshFamilyMaxAge
	if refreshTTL <= 0 {
		refreshTTL = auth.DefaultRefreshTTL
	}
	if familyAge <= 0 {
		familyAge = auth.DefaultRefreshFamilyAge
	}
	sessions, err := services.NewRefreshSessionService(services.RefreshSessionDeps{
		Tokens: tokens, Citizens: repository.NewCitizenRepository(deps.DB), Staff: repository.NewStaffAccountRepository(deps.DB),
		JWT: deps.JWT, Blacklist: deps.Blacklist, Revoker: revoker, Activity: activity,
		RefreshTTL: refreshTTL, FamilyMaxAge: familyAge,
	})
	if err != nil {
		panic(fmt.Sprintf("server: dựng dịch vụ phiên: %v", err))
	}
	return sessionServices{sessions: sessions, revoker: revoker}
}

// clientIPExtractor chọn IP client cho giới hạn đăng nhập sai và rate limit. Không cấu hình proxy tin cậy thì dùng IP
// kết nối trực tiếp: X-Forwarded-For do client tự gửi được, và Next rewrites chuyển nguyên header này (không nối IP thật,
// đã kiểm với Next 16.4.6), nên tin nó là bị né giới hạn.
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

// clientIPContext gắn IP client (chọn bởi clientIPExtractor), User-Agent và request id vào request context để service ghi activity log
// không phải nhận IP qua tham số.
func clientIPContext(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		r := c.Request()
		// middleware.RequestID() chạy trước, luôn đặt id (của client nếu hợp lệ, xem sanitizeRequestID) lên response header.
		reqID := c.Response().Header().Get(echo.HeaderXRequestID)
		ctx := auth.WithRequestID(auth.WithUserAgent(auth.WithClientIP(r.Context(), c.RealIP()), r.UserAgent()), reqID)
		c.SetRequest(r.WithContext(ctx))
		return next(c)
	}
}

// catalogInvalidator đổi *cache.VersionedCache nil thành interface nil: interface bọc con trỏ nil thì khác nil.
func catalogInvalidator(c *cache.VersionedCache) services.CatalogInvalidator {
	if c == nil {
		return nil
	}
	return c
}
