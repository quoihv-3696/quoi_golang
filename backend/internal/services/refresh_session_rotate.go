package services

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

const msgRefreshUnavailable = "Hệ thống đang bận, vui lòng thử lại sau"

// reuseGrace là cửa sổ ngay sau lần xoay mà trình lại token cũ được coi là request song song (nhiều tab cùng refresh bằng
// một cookie), không phải token bị lộ. Đủ cho độ trễ một vòng request; không cấp token nào trong cửa sổ này nên không
// mở đường replay, chỉ hoãn việc phát hiện reuse tối đa chừng ấy giây.
const reuseGrace = 10 * time.Second

// Rotate đổi refresh token thô lấy cặp token mới. Toàn bộ chạy trong MỘT transaction, khóa dòng token theo hash
// (SELECT ... FOR UPDATE) nên hai request trình cùng một token chạy tuần tự.
//
// Thuật toán:
//  1. Không có / đã thu hồi / sai loại tài khoản → 401.
//  2. Đã xoay (rotated_at khác nil):
//     - trong reuseGrace sau lần xoay: request song song (hai tab cùng hết hạn access token gửi cùng cookie). 409
//     refresh_superseded, không thu hồi, không ghi activity; handler giữ cookie (lúc này đã là token mới của request
//     thắng) để client thử lại. Trả 401 thì handler xóa cookie dùng chung, mất luôn token của tab thắng.
//     - quá reuseGrace: token cũ bị trình lại (reuse), token đã bị lộ hoặc client mất đồng bộ. Thu hồi cả family, ghi
//     activity auth.token_reuse, 401. Mạng đứt sau khi server xoay mà cookie mới chưa tới client cũng rơi vào đây
//     (chấp nhận: đăng nhập lại).
//  3. Quá hạn token hoặc hạn tối đa của family → 401.
//  4. Đọc lại tài khoản: mất → 401, khóa → 403, pwv của token lệch password_changed_at hiện tại (đã đổi / cấp lại mật
//     khẩu, mở khóa) → 401; cả ba đều thu hồi family. Đây là lớp chặn dù sót call site AccountSessionRevoker.
//  5. Xoay: chèn token con ngẫu nhiên (cùng family, hạn không vượt family_expires_at), đánh dấu cha đã xoay, dọn token
//     đã hết hạn của family (token đã xoay giữ tới hết hạn để bước 2 còn bắt được reuse), ký access token.
//
// Các nhánh thu hồi family phải COMMIT rồi mới trả lỗi (nếu trả lỗi trong transaction thì việc thu hồi bị rollback):
// closure trả nil và lỗi cho client đi qua biến verdict.
func (s *RefreshSessionService) Rotate(ctx context.Context, typ auth.TokenType, raw string) (*Session, error) {
	if raw == "" {
		return nil, invalidRefresh()
	}
	now := s.now()
	var (
		sess    *Session
		verdict error                // lỗi trả cho client sau khi transaction đã commit
		reused  *models.RefreshToken // khác nil khi phát hiện reuse, để ghi activity
	)
	err := s.Tokens.Transaction(ctx, func(tx *repository.RefreshTokenRepository) error {
		row, err := tx.FindForUpdate(ctx, auth.HashRefresh(raw))
		if errors.Is(err, repository.ErrNotFound) {
			verdict = invalidRefresh()
			return nil
		}
		if err != nil {
			return err
		}
		if row.AccountType != models.ActorType(typ) || row.RevokedAt != nil {
			verdict = invalidRefresh()
			return nil
		}
		if row.RotatedAt != nil {
			// now lấy trước khi chờ khóa dòng nên có thể sớm hơn rotated_at của request thắng: vẫn tính là trong cửa sổ.
			if now.Before(row.RotatedAt.Add(reuseGrace)) {
				// Không phải reuse nên không ghi activity, nhưng vẫn để lại dấu vết (không ghi token) phòng khi đó là replay thật.
				slog.InfoContext(ctx, "refresh token vừa xoay bị trình lại trong cửa sổ ân hạn",
					"account_type", string(typ), "account_id", row.AccountID)
				verdict = apperr.RefreshSuperseded()
				return nil
			}
			reused, verdict = row, invalidRefresh()
			return tx.RevokeFamily(ctx, row.FamilyID, now)
		}
		if !now.Before(row.ExpiresAt) || !now.Before(row.FamilyExpiresAt) {
			verdict = invalidRefresh()
			return nil
		}
		acct, err := s.loadAccount(ctx, typ, row.AccountID)
		switch {
		case errors.Is(err, repository.ErrNotFound):
			verdict = invalidRefresh()
			return tx.RevokeFamily(ctx, row.FamilyID, now)
		case err != nil:
			return err
		case acct.locked:
			verdict = apperr.AccountLocked()
			return tx.RevokeFamily(ctx, row.FamilyID, now)
		case row.PasswordVersion != auth.PasswordVersion(acct.changedAt):
			verdict = invalidRefresh()
			return tx.RevokeFamily(ctx, row.FamilyID, now)
		}
		sess, err = s.rotateRow(ctx, tx, row, typ, acct, now)
		return err
	})
	if err != nil {
		// Mọi verdict nghiệp vụ đi qua biến verdict, nên lỗi còn lại ở đây là hạ tầng (mở / commit transaction, truy vấn): 503.
		return nil, unavailable(msgRefreshUnavailable, err)
	}
	if reused != nil {
		s.logReuse(ctx, typ, reused)
	}
	if verdict != nil {
		return nil, verdict
	}
	return sess, nil
}

// logReuse ghi activity auth.token_reuse cho tài khoản bị trình lại token (không ghi token).
func (s *RefreshSessionService) logReuse(ctx context.Context, typ auth.TokenType, row *models.RefreshToken) {
	name := ""
	if acct, err := s.loadAccount(ctx, typ, row.AccountID); err == nil {
		name = acct.name
	}
	entity := models.EntityCitizen
	if typ == auth.TokenStaff {
		entity = models.EntityStaffAccount
	}
	s.Activity.Log(ctx, accountEntry(models.ActionAuthTokenReuse, row.AccountType, entity, row.AccountID, name,
		"Phát hiện dùng lại refresh token đã xoay: đã thu hồi mọi phiên của thiết bị này"))
}

// rotateRow sinh token con thay token cha và ký access token mới.
func (s *RefreshSessionService) rotateRow(ctx context.Context, tx *repository.RefreshTokenRepository, parent *models.RefreshToken,
	typ auth.TokenType, acct *accountState, now time.Time) (*Session, error) {
	sess, child, err := s.mint(ctx, tx, typ, parent.AccountID, acct.changedAt, parent.FamilyID, parent.FamilyExpiresAt, now)
	if err != nil {
		return nil, err
	}
	if err := tx.MarkRotated(ctx, parent.ID, child.ID, now); err != nil {
		return nil, err
	}
	if err := tx.PruneFamily(ctx, parent.FamilyID, now); err != nil {
		return nil, err
	}
	return sess, nil
}
