package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/labstack/echo/v5"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/cache"
	"github.com/awesome-academy/quoi_golang/backend/internal/config"
	"github.com/awesome-academy/quoi_golang/backend/internal/database"
	"github.com/awesome-academy/quoi_golang/backend/internal/jobs"
	"github.com/awesome-academy/quoi_golang/backend/internal/mailer"
	"github.com/awesome-academy/quoi_golang/backend/internal/ratelimit"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/server"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
)

// @title						Public Service Management System API
// @version					1.0
// @description				API cổng dịch vụ công (công dân) và trang quản trị (cán bộ).
// @BasePath					/api
// @securityDefinitions.apikey	BearerAuth
// @in							header
// @name						Authorization
// @description				Nhập "Bearer <token>" lấy từ API đăng nhập.
func main() {
	cfg, err := config.Load(".env")
	if err != nil {
		log.Fatalf("cấu hình: %v", err)
	}

	// Kiểm Redis trước khi động vào DB: thiếu Redis thì dừng trước khi migrate / seed.
	rdb, err := cache.Open(context.Background(), cfg.RedisURL)
	if err != nil {
		log.Fatalf("%v (đã chạy `make up` chưa?)", err)
	}

	db, err := database.Open(cfg.DatabaseURL, logger.Warn)
	if err != nil {
		log.Fatalf("kết nối PostgreSQL: %v (đã chạy `make up` chưa?)", err)
	}
	if err := database.Migrate(cfg.DatabaseURL); err != nil {
		log.Fatal(err) // lỗi đã có tiền tố "migrate: "
	}
	seed(cfg, db)
	// server.New bỏ cache danh mục của lần chạy trước (seed / migrate có thể đã đổi danh mục).
	catalogCache := cache.NewVersionedCache(rdb, services.CatalogNamespace)

	jwt, err := auth.NewJWT(cfg.JWTPrivateKey, cfg.AccessTokenTTL)
	if err != nil {
		log.Fatalf("cấu hình JWT: %v", err)
	}

	files, err := storage.NewLocal(cfg.StorageDir, cfg.MaxUploadBytes())
	if err != nil {
		log.Fatalf("cấu hình lưu trữ tệp: %v", err)
	}
	smtp, err := mailer.NewSMTP(cfg.SMTPAddr, cfg.MailFrom)
	if err != nil {
		log.Fatalf("cấu hình email: %v", err)
	}
	storageRoot, err := filepath.Abs(cfg.StorageDir) // cùng cách storage.NewLocal chuẩn hóa thư mục gốc
	if err != nil {
		log.Fatalf("cấu hình lưu trữ tệp: %v", err)
	}
	outbox := services.NewEmailOutbox(smtp)
	emails := services.NewNotificationEmailer(outbox, cfg.AppBaseURL, repository.NewApplicationStore(db),
		services.NewActivityLogService(repository.NewActivityLogRepository(db)))

	e := server.New(server.Deps{
		DB:             db,
		MaxUploadBytes: cfg.MaxUploadBytes(),
		Storage:        files,
		Emails:         emails,
		AccountEmails:  services.NewAccountEmailer(outbox, cfg.AppBaseURL),
		JWT:            jwt,
		Blacklist:      auth.NewRedisBlacklist(rdb),
		LoginThrottle:  auth.NewRedisLoginThrottle(rdb),
		UploadGuard:    ratelimit.NewRedisUploadGuard(rdb),
		RateLimiter:    ratelimit.NewRedisLimiter(rdb),
		RatePolicies:   ratelimit.Policies(cfg.RateLimitProfile),
		CatalogCache:   catalogCache,
		CookieSecure:   cfg.CookieSecure,
		TrustedProxies: cfg.TrustedProxies,

		RefreshTokenTTL:     cfg.RefreshTokenTTL,
		RefreshFamilyMaxAge: cfg.RefreshFamilyMaxAge,
		AllowedOrigins:      cfg.AllowedOrigins,

		DefaultUserPassword: cfg.DefaultUserPassword,
	})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Việc dọn tệp mồ côi chạy nền, dừng cùng server.
	sweepCtx, stopSweep := context.WithCancel(context.Background())
	go jobs.NewStorageSweeper(db, storageRoot).Run(sweepCtx)

	log.Printf("rate limit route xác thực: profile %s", cfg.RateLimitProfile)
	log.Printf("Swagger: http://localhost:%s/docs", cfg.Port)
	sc := echo.StartConfig{
		Address:         ":" + cfg.Port,
		GracefulTimeout: 10 * time.Second,
		BeforeServeFunc: func(s *http.Server) error {
			server.ConfigureHTTP(s)
			return nil
		},
	}
	err = sc.Start(ctx, e)
	stopSweep()
	// Chờ email xác nhận đang gửi trước khi đóng kết nối, tối đa 15s.
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 15*time.Second)
	outbox.Close(shutdownCtx)
	cancelShutdown()
	_ = rdb.Close()
	if sqlDB, dbErr := db.DB(); dbErr == nil {
		_ = sqlDB.Close()
	}
	if err != nil {
		log.Fatal(err)
	}
}

func seed(cfg config.Config, db *gorm.DB) {
	res, err := database.Seed(context.Background(), db, database.SeedOptions{
		SuperAdmin: database.SuperAdmin{Email: cfg.SuperAdminEmail, Password: cfg.SuperAdminPassword},
		Demo:       cfg.SeedDemo,
	})
	if err != nil {
		log.Fatalf("seed: %v", err)
	}
	for _, w := range res.Warnings {
		log.Printf("CẢNH BÁO: %s", w)
	}
	if res.SuperAdminCreated {
		log.Printf("đã tạo super admin %s", cfg.SuperAdminEmail)
	}
	if res.DemoSeeded {
		// Không in mật khẩu ra log (log có thể được gom đi nơi khác); mật khẩu demo ghi trong README.
		log.Print("đã thêm dữ liệu demo (mật khẩu tài khoản demo: xem README)")
	}
}
