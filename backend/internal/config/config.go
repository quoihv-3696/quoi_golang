package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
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

type Config struct {
	Port        string
	DatabaseURL string
	RedisURL    string
	JWTSecret   string
	SMTPAddr    string
	MailFrom    string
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
	// TrustedProxies là dải IP proxy được tin header X-Forwarded-For (vd. server Next). Rỗng = dùng IP kết nối trực tiếp.
	TrustedProxies []*net.IPNet
	// SeedDemo bật dữ liệu demo (tài khoản dùng chung mật khẩu mẫu). Mặc định tắt, chỉ bật ở dev / demo.
	SeedDemo bool
}

// Load đọc biến môi trường, ưu tiên giá trị đã có sẵn trong môi trường hơn file envFile.
// DATABASE_URL và JWT_SECRET bắt buộc: thiếu thì trả lỗi để app dừng ngay, không lặng lẽ chạy với giá trị mặc định.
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
	maxUpload, err := getIntInRange("MAX_UPLOAD_MB", defaultMaxUploadMB, 1, maxUploadMBLimit)
	if err != nil {
		return Config{}, err
	}
	// Không có khóa mặc định: quên đặt khi deploy mà dùng khóa công khai thì ai cũng giả được token.
	jwtSecret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if len(jwtSecret) < minJWTSecretLen {
		return Config{}, fmt.Errorf("JWT_SECRET thiếu hoặc quá ngắn: cần ít nhất %d ký tự (giá trị cho máy local xem .env.example)", minJWTSecretLen)
	}
	appBaseURL, err := parseAppBaseURL(getenv("APP_BASE_URL", defaultAppBaseURL))
	if err != nil {
		return Config{}, err
	}
	return Config{
		Port:                getenv("PORT", defaultPort),
		DatabaseURL:         databaseURL,
		RedisURL:            redisURL,
		JWTSecret:           jwtSecret,
		SMTPAddr:            getenv("SMTP_ADDR", defaultSMTPAddr),
		MailFrom:            getenv("MAIL_FROM", defaultMailFrom),
		AppBaseURL:          appBaseURL,
		StorageDir:          getenv("STORAGE_DIR", defaultStorageDir),
		MaxUploadMB:         maxUpload,
		SuperAdminEmail:     os.Getenv("SUPER_ADMIN_EMAIL"),
		SuperAdminPassword:  os.Getenv("SUPER_ADMIN_PASSWORD"),
		DefaultUserPassword: os.Getenv("DEFAULT_USER_PASSWORD"),
		CookieSecure:        cookieSecure,
		TrustedProxies:      trustedProxies,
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

// getIPNets đọc danh sách CIDR cách nhau bởi dấu phẩy ("10.0.0.0/8, 172.18.0.5"); IP đơn lẻ được hiểu là /32 (/128).
func getIPNets(key string) ([]*net.IPNet, error) {
	var nets []*net.IPNet
	for _, part := range strings.Split(os.Getenv(key), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if ip := net.ParseIP(part); ip != nil {
			bits := 8 * net.IPv6len
			if ip4 := ip.To4(); ip4 != nil {
				ip, bits = ip4, 8*net.IPv4len
			}
			nets = append(nets, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
			continue
		}
		_, ipNet, err := net.ParseCIDR(part)
		if err != nil {
			return nil, fmt.Errorf("%s: %q không phải IP hoặc CIDR", key, part)
		}
		nets = append(nets, ipNet)
	}
	return nets, nil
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
