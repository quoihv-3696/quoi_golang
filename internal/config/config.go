package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

const defaultDatabaseURL = "postgres://public_service:public_service@localhost:5434/public_service?sslmode=disable"

type Config struct {
	DatabaseURL        string
	SuperAdminEmail    string
	SuperAdminPassword string
	// SeedDemo bật dữ liệu demo (tài khoản dùng chung mật khẩu mẫu). Mặc định tắt, chỉ bật ở dev / demo.
	SeedDemo bool
}

// Load đọc biến môi trường, ưu tiên giá trị đã có sẵn trong môi trường hơn file envFile.
func Load(envFile string) (Config, error) {
	if err := godotenv.Load(envFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Config{}, fmt.Errorf("đọc %s: %w", envFile, err)
	}
	seedDemo, err := getbool("SEED_DEMO")
	if err != nil {
		return Config{}, err
	}
	return Config{
		DatabaseURL:        getenv("DATABASE_URL", defaultDatabaseURL),
		SuperAdminEmail:    os.Getenv("SUPER_ADMIN_EMAIL"),
		SuperAdminPassword: os.Getenv("SUPER_ADMIN_PASSWORD"),
		SeedDemo:           seedDemo,
	}, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getbool(key string) (bool, error) {
	v := os.Getenv(key)
	if v == "" {
		return false, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s=%q: cần true hoặc false", key, v)
	}
	return b, nil
}
