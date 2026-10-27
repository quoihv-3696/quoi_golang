package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL        string
	SuperAdminEmail    string
	SuperAdminPassword string
	// SeedDemo bật dữ liệu demo (tài khoản dùng chung mật khẩu mẫu). Mặc định tắt, chỉ bật ở dev / demo.
	SeedDemo bool
}

// Load đọc biến môi trường, ưu tiên giá trị đã có sẵn trong môi trường hơn file envFile.
// DATABASE_URL bắt buộc: thiếu thì trả lỗi để app dừng ngay, không lặng lẽ kết nối DB mặc định.
func Load(envFile string) (Config, error) {
	if err := godotenv.Load(envFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Config{}, fmt.Errorf("đọc %s: %w", envFile, err)
	}
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return Config{}, errors.New("thiếu DATABASE_URL: đặt trong biến môi trường hoặc file .env (giá trị cho máy local xem .env.example)")
	}
	seedDemo, err := getbool("SEED_DEMO")
	if err != nil {
		return Config{}, err
	}
	return Config{
		DatabaseURL:        databaseURL,
		SuperAdminEmail:    os.Getenv("SUPER_ADMIN_EMAIL"),
		SuperAdminPassword: os.Getenv("SUPER_ADMIN_PASSWORD"),
		SeedDemo:           seedDemo,
	}, nil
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
