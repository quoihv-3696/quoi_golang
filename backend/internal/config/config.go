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

const (
	defaultPort        = "8080"
	defaultSMTPAddr    = "localhost:1025"
	defaultMailFrom    = "Dịch vụ công <no-reply@dvc.local>"
	defaultStorageDir  = "./storage"
	defaultMaxUploadMB = 10
	maxUploadMBLimit   = 100
	minJWTSecretLen    = 32
)

// DevJWTSecret là khóa mặc định khi JWT_SECRET trống, chỉ dùng trên máy dev; main.go cảnh báo khi còn dùng nó.
const DevJWTSecret = "dev-only-secret-change-me-32-bytes-min"

type Config struct {
	Port               string
	DatabaseURL        string
	RedisURL           string
	JWTSecret          string
	SMTPAddr           string
	MailFrom           string
	StorageDir         string
	MaxUploadMB        int
	SuperAdminEmail    string
	SuperAdminPassword string
	// DefaultUserPassword là mật khẩu gán cho tài khoản tạo bằng import CSV (bắt đổi ở lần đăng nhập đầu).
	DefaultUserPassword string
	// AdminCookieSecure bật cờ Secure cho cookie đăng nhập admin; bật khi chạy sau HTTPS.
	AdminCookieSecure bool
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
	cookieSecure, err := getbool("ADMIN_COOKIE_SECURE")
	if err != nil {
		return Config{}, err
	}
	maxUpload, err := getIntInRange("MAX_UPLOAD_MB", defaultMaxUploadMB, 1, maxUploadMBLimit)
	if err != nil {
		return Config{}, err
	}
	if v := os.Getenv("JWT_SECRET"); v != "" && len(v) < minJWTSecretLen {
		return Config{}, fmt.Errorf("JWT_SECRET quá ngắn: cần ít nhất %d ký tự", minJWTSecretLen)
	}
	return Config{
		Port:                getenv("PORT", defaultPort),
		DatabaseURL:         databaseURL,
		RedisURL:            os.Getenv("REDIS_URL"),
		JWTSecret:           getenv("JWT_SECRET", DevJWTSecret),
		SMTPAddr:            getenv("SMTP_ADDR", defaultSMTPAddr),
		MailFrom:            getenv("MAIL_FROM", defaultMailFrom),
		StorageDir:          getenv("STORAGE_DIR", defaultStorageDir),
		MaxUploadMB:         maxUpload,
		SuperAdminEmail:     os.Getenv("SUPER_ADMIN_EMAIL"),
		SuperAdminPassword:  os.Getenv("SUPER_ADMIN_PASSWORD"),
		DefaultUserPassword: os.Getenv("DEFAULT_USER_PASSWORD"),
		AdminCookieSecure:   cookieSecure,
		SeedDemo:            seedDemo,
	}, nil
}

// MaxUploadBytes là giới hạn kích thước một tệp tải lên, tính bằng byte.
func (c Config) MaxUploadBytes() int64 {
	return int64(c.MaxUploadMB) << 20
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

func getIntInRange(key string, fallback, minValue, maxValue int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < minValue || n > maxValue {
		return 0, fmt.Errorf("%s=%q: cần số nguyên từ %d đến %d", key, v, minValue, maxValue)
	}
	return n, nil
}
