package email

import (
	"context"
	"math/rand/v2"
	"time"
)

// Cận backoff mặc định khi gặp lỗi hạ tầng liên tiếp.
const (
	defaultBackoffMin = time.Second
	defaultBackoffMax = 30 * time.Second
)

// infraBackoff là thời gian chờ của MỘT worker giữa các lỗi hạ tầng liên tiếp (DB, publish): gấp đôi mỗi lần tới max, về
// min khi một delivery xử lý xong. Mỗi worker giữ riêng nên không cần khóa.
type infraBackoff struct {
	min, max, cur time.Duration
}

func newInfraBackoff(min, max time.Duration) *infraBackoff {
	return &infraBackoff{min: min, max: max, cur: min}
}

// next trả thời gian chờ lần này (jitter trong [cur/2, cur)) rồi tăng gấp đôi cho lần sau.
func (b *infraBackoff) next() time.Duration {
	d := b.cur/2 + rand.N(max(b.cur/2, 1))
	b.cur = min(b.cur*2, b.max)
	return d
}

func (b *infraBackoff) reset() { b.cur = b.min }

// sleepCtx chờ d; false nếu ctx bị hủy trước.
func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
