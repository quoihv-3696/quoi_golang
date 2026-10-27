package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/labstack/echo/v5"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/awesome-academy/quoi_golang/backend/internal/config"
	"github.com/awesome-academy/quoi_golang/backend/internal/database"
	"github.com/awesome-academy/quoi_golang/backend/internal/server"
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

	db, err := database.Open(cfg.DatabaseURL, logger.Warn)
	if err != nil {
		log.Fatalf("kết nối PostgreSQL: %v (đã chạy `make up` chưa?)", err)
	}
	if err := database.Migrate(cfg.DatabaseURL); err != nil {
		log.Fatal(err) // lỗi đã có tiền tố "migrate: "
	}
	seed(cfg, db)
	if cfg.JWTSecret == config.DevJWTSecret {
		log.Printf("CẢNH BÁO: JWT_SECRET chưa đặt, đang dùng khóa dev công khai; ai cũng giả được token. Chỉ dùng trên máy dev")
	}

	e := server.New(server.Deps{DB: db, MaxUploadBytes: cfg.MaxUploadBytes()})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Printf("Swagger: http://localhost:%s/docs", cfg.Port)
	sc := echo.StartConfig{
		Address:         ":" + cfg.Port,
		GracefulTimeout: 10 * time.Second,
		BeforeServeFunc: func(s *http.Server) error {
			// Chặn client gửi header nhỏ giọt để giữ kết nối (slowloris). Không đặt ReadTimeout vì tải tệp có thể lâu.
			s.ReadHeaderTimeout = 10 * time.Second
			s.IdleTimeout = 2 * time.Minute
			return nil
		},
	}
	err = sc.Start(ctx, e)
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
		log.Printf("đã thêm dữ liệu demo (mật khẩu mọi tài khoản demo: %s)", database.SeedPassword)
	}
}
