package ratelimit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/go-redis/redis_rate/v10"
)

// Policy là một bucket GCRA. Name nằm trong key Redis (rl:<Name>:<subject>) nên mỗi route / đối tượng một tên riêng.
// FailOpen: kho đếm (Redis) lỗi thì cho request qua và ghi log thay vì trả 503 — chỉ dùng cho bucket mà chặn nhầm còn
// hại hơn để lọt (refresh: chặn là đăng xuất người dùng hàng loạt khi Redis chập chờn).
type Policy struct {
	Name     string
	Limit    redis_rate.Limit
	FailOpen bool
}

// Result là kết quả kiểm một bucket. Limit là sức chứa bucket (burst: số request được gửi dồn ngay), Remaining là số
// request còn được gửi ngay; bị chặn thì RetryAfter > 0. ResetAfter là thời gian tới khi bucket đầy lại.
type Result struct {
	Allowed    bool
	Limit      int
	Remaining  int
	RetryAfter time.Duration
	ResetAfter time.Duration
}

// Limiter kiểm và tính một request vào bucket (p, subject). Lỗi trả về là lỗi kho đếm: nơi gọi quyết định 503 hay cho
// qua theo p.FailOpen. Request bị chặn không bị tính.
type Limiter interface {
	Allow(ctx context.Context, p Policy, subject string) (Result, error)
}

// Tighter chọn kết quả chặt hơn khi một request đi qua nhiều bucket: bị chặn thắng được qua; cùng bị chặn thì chờ lâu
// hơn thắng; cùng được qua thì còn ít lượt hơn thắng (bằng nhau thì bucket lâu đầy lại hơn).
func Tighter(a, b Result) Result {
	switch {
	case a.Allowed != b.Allowed:
		if !a.Allowed {
			return a
		}
		return b
	case !a.Allowed:
		if b.RetryAfter > a.RetryAfter {
			return b
		}
		return a
	case b.Remaining < a.Remaining || (b.Remaining == a.Remaining && b.ResetAfter > a.ResetAfter):
		return b
	default:
		return a
	}
}

// HashSubject băm định danh (CCCD, email, refresh token) trước khi đưa vào key: key Redis không chứa giá trị gốc và có
// độ dài cố định dù client gửi chuỗi dài. sha256 không muối của CCCD (12 chữ số) vẫn dò ngược được bằng vét cạn, nên
// Redis phải được bảo vệ như DB; refresh token ngẫu nhiên 256 bit thì không dò được.
func HashSubject(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
