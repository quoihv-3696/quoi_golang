// Package outbox là relay của transactional outbox: đọc event chưa publish trong bảng outbox_events (ghi cùng transaction
// với thay đổi dữ liệu) và đẩy sang exchange psms.events của RabbitMQ. Giao at-least-once: consumer chống trùng theo id.
package outbox

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/events"
)

const (
	// batchSize là số event tối đa mỗi lô (hằng số: buffer basic.return của publisher tính theo nó).
	batchSize = 50
	// pollInterval là nhịp đọc khi lô trước không đầy (kể cả outbox rỗng): event chờ tối đa ~0,5s trước khi publish, nên
	// chuông / chat / email tới < 1s sau thao tác kể cả trường hợp xấu nhất (nhịp 1s đo được 1003ms). Mỗi instance 2 câu
	// query / giây trên partial index ix_outbox_events_due, rất nhẹ.
	pollInterval = 500 * time.Millisecond
	// batchTimeout là hạn CHUNG cho publish + confirm của cả lô: row bị khóa ≤ hạn này + thời gian DB, không phải hạn × số
	// message.
	batchTimeout = 5 * time.Second
	// minBackoff → maxBackoff: chờ sau lỗi (RabbitMQ hoặc DB), gấp đôi mỗi lần lỗi liên tiếp, có jitter.
	minBackoff = time.Second
	maxBackoff = 30 * time.Second
	// lagCheckEvery / lagWarnAfter: mỗi phút đo tuổi event chờ lâu nhất, quá 5 phút thì log WARN.
	lagCheckEvery = time.Minute
	lagWarnAfter  = 5 * time.Minute
)

// Message là một event đã dựng envelope, sẵn sàng publish với routing key = Type.
type Message struct {
	ID         string
	Type       string
	OccurredAt time.Time
	Body       []byte
}

// Outcome là kết quả publish một message.
type Outcome int

const (
	NotSent     Outcome = iota // chưa gửi (lô dừng trước): row giữ nguyên
	Acked                      // broker xác nhận
	Nacked                     // broker từ chối, hoặc channel đóng trước khi có xác nhận
	Unconfirmed                // đã gửi nhưng hết hạn lô vẫn chưa có xác nhận
)

// Result là kết quả của một message; Returned = broker trả lại vì không queue nào nhận (mandatory).
type Result struct {
	Outcome  Outcome
	Returned bool
	Err      error
}

// Publisher gửi lô message lên RabbitMQ (AMQPPublisher; test thay bằng bản giả để tạo lỗi).
type Publisher interface {
	Connect(ctx context.Context) error
	// PublishBatch trả kết quả theo thứ tự msgs; lỗi khác nil = kết nối hỏng / lô quá hạn (publisher đã tự đóng).
	PublishBatch(ctx context.Context, msgs []Message) ([]Result, error)
	Close()
}

// Relay chạy vòng đọc outbox → publish. Nhiều instance API chạy cùng lúc an toàn (FOR UPDATE SKIP LOCKED chia lô).
type Relay struct {
	repo *repository.OutboxRepository
	pub  Publisher
	// Durable cho biết type có queue bền phải nhận (mặc định events.Durable): bị broker trả lại thì là lỗi, thử lại sau.
	Durable      func(typ string) bool
	lastLagCheck time.Time
}

func NewRelay(db *gorm.DB, pub Publisher) *Relay {
	return &Relay{repo: repository.NewOutboxRepository(db), pub: pub, Durable: events.Durable}
}

// errBroker bọc lỗi phía RabbitMQ để vòng lặp chờ backoff thay vì đọc lại ngay.
type errBroker struct{ err error }

func (e errBroker) Error() string { return e.err.Error() }
func (e errBroker) Unwrap() error { return e.err }

// Run lặp tới khi ctx bị hủy: lô đầy thì chạy tiếp ngay; lô không đầy (kể cả rỗng) chờ pollInterval; lỗi chờ backoff
// 1s → 30s. Hủy ctx thì lô đang chạy vẫn làm xong (≤ batchTimeout + DB) rồi đóng publisher.
func (r *Relay) Run(ctx context.Context) {
	defer r.pub.Close()
	backoff := minBackoff
	for {
		n, err := r.runBatch(ctx)
		var wait time.Duration
		switch {
		case err != nil:
			// Cả lỗi DB cũng chờ backoff: ghi kết quả lỗi SAU khi đã publish thì lô rollback và lần sau gửi lại cả lô, không
			// chờ thì lặp gửi trùng mỗi giây.
			wait = jitter(backoff)
			backoff = min(backoff*2, maxBackoff)
			r.logError(ctx, err, wait)
		case n == batchSize:
			backoff = minBackoff
		default:
			wait, backoff = pollInterval, minBackoff
		}
		r.checkLag(ctx)
		if !sleep(ctx, wait) {
			return
		}
	}
}

func (r *Relay) logError(ctx context.Context, err error, wait time.Duration) {
	if be := (errBroker{}); errors.As(err, &be) {
		slog.WarnContext(ctx, "outbox: lỗi RabbitMQ, thử lại", slog.Any("error", err), slog.Duration("retry_in", wait))
		return
	}
	slog.ErrorContext(ctx, "outbox: lỗi đọc / ghi outbox, thử lại", slog.Any("error", err), slog.Duration("retry_in", wait))
}

// checkLag log WARN khi event chờ lâu nhất quá lagWarnAfter, tối đa một lần mỗi lagCheckEvery.
func (r *Relay) checkLag(ctx context.Context) {
	if time.Since(r.lastLagCheck) < lagCheckEvery {
		return
	}
	r.lastLagCheck = time.Now()
	lag, err := r.repo.OldestUnpublishedAge(ctx)
	if err == nil && lag > lagWarnAfter {
		slog.WarnContext(ctx, "outbox: event chờ publish quá lâu", slog.Duration("lag", lag.Round(time.Second)))
	}
}

// jitter trả thời gian chờ ngẫu nhiên trong [d/2, d): nhiều instance cùng lỗi không thử lại cùng nhịp.
func jitter(d time.Duration) time.Duration {
	return d/2 + rand.N(d/2)
}

// sleep chờ d (0 = không chờ); false nếu ctx bị hủy.
func sleep(ctx context.Context, d time.Duration) bool {
	if ctx.Err() != nil {
		return false
	}
	if d <= 0 {
		return true
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
