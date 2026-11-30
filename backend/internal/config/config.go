package config

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/ratelimit"
)

const (
	defaultPort        = "8080"
	defaultSMTPAddr    = "localhost:1025"
	defaultMailFrom    = "Dịch vụ công <no-reply@dvc.local>"
	defaultStorageDir  = "./storage"
	defaultMaxUploadMB = 10
	maxUploadMBLimit   = 100
)

type Config struct {
	Port        string
	DatabaseURL string
	RedisURL    string
	// RabbitMQURL (RABBITMQ_URL) là broker relay outbox đẩy event tới.
	RabbitMQURL string
	// JWTPrivateKey ký access token Ed25519 (JWT_PRIVATE_KEY); chỉ API giữ khóa riêng.
	JWTPrivateKey ed25519.PrivateKey
	// AccessTokenTTL (ACCESS_TOKEN_TTL), RefreshTokenTTL (REFRESH_TOKEN_TTL) và RefreshFamilyMaxAge
	// (REFRESH_FAMILY_MAX_AGE, tuổi tối đa của chuỗi refresh token kể từ lúc đăng nhập).
	AccessTokenTTL      time.Duration
	RefreshTokenTTL     time.Duration
	RefreshFamilyMaxAge time.Duration
	// AllowedOrigins (APP_ALLOWED_ORIGINS) là các origin được gọi /refresh và /logout từ trình duyệt (chống CSRF).
	AllowedOrigins []string
	SMTPAddr       string
	// EmailTransport (EMAIL_TRANSPORT) chọn nơi gửi email thông báo: queue (mặc định, notification-service) hoặc memory.
	// Email tài khoản luôn do API gửi, nên SMTP_ADDR / MAIL_FROM vẫn dùng ở cả hai chế độ.
	EmailTransport EmailTransport
	MailFrom       string
	// AppBaseURL là gốc địa chỉ frontend (không có "/" cuối); email dựng link hồ sơ / đăng nhập từ đây, không từ header request.
	AppBaseURL         string
	StorageDir         string
	MaxUploadMB        int
	SuperAdminEmail    string
	SuperAdminPassword string
	// DefaultUserPassword là mật khẩu gán cho tài khoản tạo bằng import CSV (bắt đổi ở lần đăng nhập đầu).
	DefaultUserPassword string
	// CookieSecure bật cờ Secure cho cookie đăng nhập (admin_token, citizen_token). Không đặt thì bật: quên cấu hình khi
	// deploy không được làm lộ cookie qua HTTP; chạy local bằng http thì đặt COOKIE_SECURE=false.
	CookieSecure bool
	// TrustedProxies là dải IP proxy được tin header X-Forwarded-For (vd. server Next). Rỗng = dùng IP kết nối trực tiếp;
	// bắt buộc khi CookieSecure (xem checkTrustedProxies).
	TrustedProxies []*net.IPNet
	// RateLimitProfile (RATE_LIMIT_PROFILE) chọn bộ giới hạn của route xác thực: standard hoặc relaxed (dev / e2e).
	RateLimitProfile ratelimit.Profile
	// SeedDemo bật dữ liệu demo (tài khoản dùng chung mật khẩu mẫu). Mặc định tắt, chỉ bật ở dev / demo.
	SeedDemo bool
	// DigestCron (DIGEST_CRON) là lịch chạy digest hồ sơ tồn đọng (giờ VN); DigestStaleDays (DIGEST_STALE_DAYS) là số
	// ngày không có thao tác thì hồ sơ coi là tồn đọng.
	DigestCron      string
	DigestStaleDays int
}

// Load đọc biến môi trường, ưu tiên giá trị đã có sẵn trong môi trường hơn file envFile.
// DATABASE_URL, REDIS_URL, RABBITMQ_URL và JWT_PRIVATE_KEY bắt buộc: thiếu thì trả lỗi để app dừng ngay, không lặng lẽ chạy với giá trị mặc định.
func Load(envFile string) (Config, error) {
	if err := godotenv.Load(envFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Config{}, fmt.Errorf("đọc %s: %w", envFile, err)
	}
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return Config{}, errors.New("thiếu DATABASE_URL: đặt trong biến môi trường hoặc file .env (giá trị cho máy local xem .env.example)")
	}
	// Redis giữ danh sách token đã đăng xuất: thiếu thì token đã logout vẫn dùng được.
	redisURL := strings.TrimSpace(os.Getenv("REDIS_URL"))
	if redisURL == "" {
		return Config{}, errors.New("thiếu REDIS_URL: đặt trong biến môi trường hoặc file .env (giá trị cho máy local xem .env.example)")
	}
	rabbitURL, err := loadRabbitMQURL()
	if err != nil {
		return Config{}, err
	}
	emailTransport, err := loadEmailTransport()
	if err != nil {
		return Config{}, err
	}
	seedDemo, err := getbool("SEED_DEMO")
	if err != nil {
		return Config{}, err
	}
	// COOKIE_SECURE áp cho cookie đăng nhập admin và công dân; ADMIN_COOKIE_SECURE là tên cũ (trước phase 09), vẫn đọc
	// khi chưa đặt tên mới để file .env cũ không hỏng.
	cookieKey := "COOKIE_SECURE"
	if os.Getenv(cookieKey) == "" {
		cookieKey = "ADMIN_COOKIE_SECURE"
	}
	cookieSecure, err := getboolDefault(cookieKey, true)
	if err != nil {
		return Config{}, err
	}
	trustedProxies, err := getIPNets("TRUSTED_PROXIES")
	if err != nil {
		return Config{}, err
	}
	if err := checkTrustedProxies(cookieSecure, trustedProxies); err != nil {
		return Config{}, err
	}
	rateLimitProfile, err := loadRateLimitProfile(cookieSecure)
	if err != nil {
		return Config{}, err
	}
	maxUpload, err := getIntInRange("MAX_UPLOAD_MB", defaultMaxUploadMB, 1, maxUploadMBLimit)
	if err != nil {
		return Config{}, err
	}
	jwtKey, err := loadJWTPrivateKey()
	if err != nil {
		return Config{}, err
	}
	accessTTL, err := getDuration("ACCESS_TOKEN_TTL", auth.DefaultAccessTTL)
	if err != nil {
		return Config{}, err
	}
	refreshTTL, err := getDuration("REFRESH_TOKEN_TTL", auth.DefaultRefreshTTL)
	if err != nil {
		return Config{}, err
	}
	familyAge, err := getDuration("REFRESH_FAMILY_MAX_AGE", auth.DefaultRefreshFamilyAge)
	if err != nil {
		return Config{}, err
	}
	appBaseURL, err := parseAppBaseURL(getenv("APP_BASE_URL", defaultAppBaseURL))
	if err != nil {
		return Config{}, err
	}
	allowedOrigins, err := loadAllowedOrigins(appBaseURL)
	if err != nil {
		return Config{}, err
	}
	digestCron, err := loadDigestCron()
	if err != nil {
		return Config{}, err
	}
	digestStaleDays, err := getIntInRange("DIGEST_STALE_DAYS", defaultDigestStaleDays, 1, maxDigestStaleDays)
	if err != nil {
		return Config{}, err
	}
	return Config{
		Port:                getenv("PORT", defaultPort),
		DatabaseURL:         databaseURL,
		RedisURL:            redisURL,
		RabbitMQURL:         rabbitURL,
		JWTPrivateKey:       jwtKey,
		AccessTokenTTL:      accessTTL,
		RefreshTokenTTL:     refreshTTL,
		RefreshFamilyMaxAge: familyAge,
		AllowedOrigins:      allowedOrigins,
		SMTPAddr:            getenv("SMTP_ADDR", defaultSMTPAddr),
		EmailTransport:      emailTransport,
		MailFrom:            getenv("MAIL_FROM", defaultMailFrom),
		AppBaseURL:          appBaseURL,
		StorageDir:          getenv("STORAGE_DIR", defaultStorageDir),
		MaxUploadMB:         maxUpload,
		SuperAdminEmail:     os.Getenv("SUPER_ADMIN_EMAIL"),
		SuperAdminPassword:  os.Getenv("SUPER_ADMIN_PASSWORD"),
		DefaultUserPassword: os.Getenv("DEFAULT_USER_PASSWORD"),
		CookieSecure:        cookieSecure,
		TrustedProxies:      trustedProxies,
		RateLimitProfile:    rateLimitProfile,
		SeedDemo:            seedDemo,
		DigestCron:          digestCron,
		DigestStaleDays:     digestStaleDays,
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
	return getboolDefault(key, false)
}

func getboolDefault(key string, fallback bool) (bool, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s=%q: cần true hoặc false", key, v)
	}
	return b, nil
}
