package main

import (
	"context"
	"log"

	"gorm.io/gorm/logger"

	"github.com/awesome-academy/quoi_golang/backend/internal/config"
	"github.com/awesome-academy/quoi_golang/backend/internal/database"
)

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
	log.Printf("database sẵn sàng")
}
