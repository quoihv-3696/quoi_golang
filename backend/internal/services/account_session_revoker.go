package services

import (
	"context"
	"log/slog"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// AccountSessionRevoker là chỗ DUY NHẤT thu hồi mọi phiên của một tài khoản (đổi / cấp lại mật khẩu, khóa, mở khóa, xóa).
// Hai việc: (1) thu hồi mọi refresh token của tài khoản, (2) ghi mốc thu hồi lên Redis cho bên kiểm token không đọc DB
// (gateway). REST API vẫn an toàn dù sót một trong hai: mỗi request đọc lại tài khoản (so pwv, trạng thái) và refresh
// kiểm lại tài khoản, nên lỗi ở đây chỉ được ghi log chứ không làm hỏng thao tác đã commit.
type AccountSessionRevoker struct {
	tokens *repository.RefreshTokenRepository
	outbox *repository.OutboxRepository
	// cutoffs nil = chưa có bên kiểm token nào đọc Redis (test, chạy không gateway): bỏ qua bước ghi mốc.
	cutoffs   auth.AccountCutoffStore
	cutoffTTL time.Duration
	now       func() time.Time
}

// NewAccountSessionRevoker: outbox nhận event account.sessions_revoked; cutoffTTL là thời hạn access token (ACCESS_TOKEN_TTL): token cũ hơn đã tự hết hạn nên mốc
// không cần sống lâu hơn.
func NewAccountSessionRevoker(tokens *repository.RefreshTokenRepository, outbox *repository.OutboxRepository, cutoffs auth.AccountCutoffStore, cutoffTTL time.Duration) *AccountSessionRevoker {
	return &AccountSessionRevoker{tokens: tokens, outbox: outbox, cutoffs: cutoffs, cutoffTTL: cutoffTTL, now: time.Now}
}

// RevokeAll thu hồi mọi refresh token của tài khoản và ghi mốc cutoff (micro giây Unix) lên Redis: token có pwv nhỏ hơn
// cutoff bị chặn, token có pwv >= cutoff còn dùng được.
//   - Đổi / cấp lại mật khẩu, mở khóa: cutoff = password_changed_at mới (cũng là pwv của token cấp sau đó) nên token cũ
//     bị chặn còn token mới qua. So pwv chứ không so iat vì iat chỉ chính xác tới giây.
//   - Khóa, xóa: cutoff = lúc thao tác (RevokeAllNow); mọi token đang có đều có pwv nhỏ hơn.
func (r *AccountSessionRevoker) RevokeAll(ctx context.Context, typ auth.TokenType, id uint, cutoff int64) {
	// Thao tác của quản trị viên đã commit: client ngắt kết nối giữa chừng không được bỏ dở việc thu hồi.
	ctx = context.WithoutCancel(ctx)
	if err := r.tokens.RevokeAccount(ctx, models.ActorType(typ), id, r.now()); err != nil {
		slog.ErrorContext(ctx, "thu hồi refresh token của tài khoản thất bại", "account_type", string(typ), "account_id", id, "error", err)
	}
	if r.cutoffs != nil {
		if err := r.cutoffs.SetAccountCutoff(ctx, typ, id, cutoff, r.cutoffTTL); err != nil {
			slog.ErrorContext(ctx, "ghi mốc thu hồi lên Redis thất bại", "account_type", string(typ), "account_id", id, "error", err)
		}
	}
	// Event cho notification-service đẩy phiên bị thu hồi tới client; luôn ghi dù không có Redis. Best-effort như các
	// bước trên: thao tác đã commit, lỗi chỉ ghi log.
	if err := addSessionsRevoked(ctx, r.outbox, typ, id, cutoff); err != nil {
		slog.ErrorContext(ctx, "ghi event thu hồi phiên vào outbox thất bại", "account_type", string(typ), "account_id", id, "error", err)
	}
}

// RevokeAllNow là RevokeAll với cutoff = bây giờ (khóa, xóa tài khoản).
func (r *AccountSessionRevoker) RevokeAllNow(ctx context.Context, typ auth.TokenType, id uint) {
	r.RevokeAll(ctx, typ, id, r.now().UnixMicro())
}
