package realtime

import (
	"context"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/go-redis/redis_rate/v10"
)

const (
	defaultMaxUnauth      = 1000 // socket chưa xác thực tối đa mỗi instance
	defaultMaxUnauthPerIP = 20
	upgradeCallTimeout    = 200 * time.Millisecond
	upgradeKeyPrefix      = "rl:ws-upgrade:"
)

// defaultUpgradeLimit: 60 upgrade / phút / IP, cho dồn tối đa 20 (GCRA).
var defaultUpgradeLimit = redis_rate.Limit{Rate: 60, Burst: 20, Period: time.Minute}

// limits giữ giới hạn trước khi xác thực: số socket chưa auth (toàn instance và theo IP, đếm trong bộ nhớ) và tốc độ
// upgrade theo IP (Redis, chung các instance).
type limits struct {
	maxUnauth, maxPerIP int
	limiter             *redis_rate.Limiter // nil: không giới hạn tốc độ upgrade
	limit               redis_rate.Limit
	keyPrefix           string

	mu    sync.Mutex
	total int
	perIP map[string]int
}

func newLimits(o Options, limiter *redis_rate.Limiter) *limits {
	l := &limits{maxUnauth: o.MaxUnauth, maxPerIP: o.MaxUnauthPerIP, limiter: limiter, limit: o.UpgradeLimit,
		keyPrefix: upgradeKeyPrefix + o.RateKeyPrefix, perIP: map[string]int{}}
	if l.maxUnauth <= 0 {
		l.maxUnauth = defaultMaxUnauth
	}
	if l.maxPerIP <= 0 {
		l.maxPerIP = defaultMaxUnauthPerIP
	}
	if l.limit.Rate <= 0 {
		l.limit = defaultUpgradeLimit
	}
	return l
}

// allowUpgrade tính một upgrade của ip vào bucket. Redis lỗi thì cho qua + WARN (chặn nhầm người dùng thật còn hại hơn
// để lọt: các giới hạn socket trong bộ nhớ vẫn còn).
func (l *limits) allowUpgrade(ctx context.Context, ip string) bool {
	if l.limiter == nil {
		return true
	}
	ctx, cancel := context.WithTimeout(ctx, upgradeCallTimeout)
	defer cancel()
	res, err := l.limiter.Allow(ctx, l.keyPrefix+ip, l.limit)
	if err != nil {
		slog.WarnContext(ctx, "ws: không kiểm được giới hạn upgrade, cho qua", slog.Any("error", err))
		return true
	}
	return res.Allowed > 0
}

// acquireUnauth giữ một chỗ cho socket chưa xác thực của ip; ok = false khi instance hoặc IP đã đủ. release trả chỗ,
// gọi nhiều lần cũng chỉ trả một lần.
func (l *limits) acquireUnauth(ip string) (release func(), ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.total >= l.maxUnauth || l.perIP[ip] >= l.maxPerIP {
		return func() {}, false
	}
	l.total++
	l.perIP[ip]++
	var once sync.Once
	return func() {
		once.Do(func() {
			l.mu.Lock()
			defer l.mu.Unlock()
			l.total--
			if l.perIP[ip]--; l.perIP[ip] <= 0 {
				delete(l.perIP, ip)
			}
		})
	}, true
}

// clientIP là host của RemoteAddr (không tin X-Forwarded-For: gateway chưa đứng sau proxy tin cậy nào).
func clientIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return remoteAddr
	}
	return host
}
