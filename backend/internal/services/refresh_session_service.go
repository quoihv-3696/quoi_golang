package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// msgInvalidRefresh dùng chung cho mọi lý do refresh token không dùng được: client chỉ cần biết phải đăng nhập lại.
const msgInvalidRefresh = "Phiên đăng nhập không hợp lệ hoặc đã hết hạn"

// maxUserAgentLen là độ dài User-Agent lưu cùng refresh token.
const maxUserAgentLen = 255

// logoutTimeout giới hạn phần thu hồi của đăng xuất, vốn chạy tách khỏi context của request.
const logoutTimeout = 5 * time.Second

// Session là cặp token vừa cấp: access token (Bearer) và refresh token thô (chỉ đi qua Set-Cookie, không bao giờ vào
// JSON hay log).
type Session struct {
	Token            string
	Claims           *auth.Claims
	RefreshToken     string
	RefreshExpiresAt time.Time
}

// RefreshSessionDeps gom thứ RefreshSessionService cần; RefreshTTL / FamilyMaxAge phải dương.
type RefreshSessionDeps struct {
	Tokens       *repository.RefreshTokenRepository
	Citizens     *repository.CitizenRepository
	Staff        *repository.StaffAccountRepository
	JWT          *auth.JWT
	Blacklist    auth.TokenBlacklist
	Revoker      *AccountSessionRevoker
	Activity     ActivityRecorder
	RefreshTTL   time.Duration
	FamilyMaxAge time.Duration
}

// RefreshSessionService cấp, xoay và thu hồi phiên đăng nhập (access token Ed25519 + refresh token xoay vòng) cho cả
// công dân và cán bộ.
type RefreshSessionService struct {
	RefreshSessionDeps
	now func() time.Time
}

func NewRefreshSessionService(deps RefreshSessionDeps) (*RefreshSessionService, error) {
	if deps.RefreshTTL <= 0 || deps.FamilyMaxAge <= 0 {
		return nil, errors.New("thời hạn refresh token và tuổi tối đa của family phải dương")
	}
	return &RefreshSessionService{RefreshSessionDeps: deps, now: time.Now}, nil
}

// Issue mở một family mới (đăng nhập hoặc sau khi đổi mật khẩu) và cấp cặp token đầu tiên. changedAt là
// password_changed_at đọc cùng lúc với hash vừa kiểm: nó thành pwv của access token và của refresh token.
func (s *RefreshSessionService) Issue(ctx context.Context, typ auth.TokenType, id uint, changedAt *time.Time) (*Session, error) {
	familyID, err := auth.NewFamilyID()
	if err != nil {
		return nil, err
	}
	now := s.now()
	familyExpires := now.Add(s.FamilyMaxAge)
	sess, _, err := s.mint(ctx, s.Tokens, typ, id, changedAt, familyID, familyExpires, now)
	if err != nil {
		return nil, err
	}
	// Dọn token hết hạn của tài khoản: bảng không phình dần. Lỗi dọn không được làm hỏng đăng nhập.
	if err := s.Tokens.DeleteExpired(ctx, models.ActorType(typ), id, now); err != nil {
		slog.WarnContext(ctx, "dọn refresh token hết hạn thất bại", "account_type", string(typ), "account_id", id, "error", err)
	}
	return sess, nil
}

// Reissue thu hồi mọi phiên cũ của tài khoản rồi mở phiên mới (đổi mật khẩu): token cũ có pwv nhỏ hơn changedAt
// nên bị chặn, token mới mang pwv == changedAt.
func (s *RefreshSessionService) Reissue(ctx context.Context, typ auth.TokenType, id uint, changedAt time.Time) (*Session, error) {
	s.Revoker.RevokeAll(ctx, typ, id, changedAt.UnixMicro())
	return s.Issue(ctx, typ, id, &changedAt)
}

// mint ký access token và ghi refresh token mới vào family; trả thêm dòng vừa ghi (có ID).
func (s *RefreshSessionService) mint(ctx context.Context, tokens *repository.RefreshTokenRepository, typ auth.TokenType, id uint,
	changedAt *time.Time, familyID string, familyExpires, now time.Time) (*Session, *models.RefreshToken, error) {
	access, claims, err := s.JWT.Sign(id, typ, changedAt)
	if err != nil {
		return nil, nil, fmt.Errorf("ký token: %w", err)
	}
	raw, hash, err := auth.NewRefreshToken()
	if err != nil {
		return nil, nil, err
	}
	row := &models.RefreshToken{
		TokenHash: hash, FamilyID: familyID, AccountType: models.ActorType(typ), AccountID: id,
		PasswordVersion: claims.PasswordVersion, CreatedAt: now, FamilyExpiresAt: familyExpires,
		ExpiresAt: minTime(now.Add(s.RefreshTTL), familyExpires),
		CreatedIP: auth.ClientIP(ctx), UserAgent: truncateRunes(auth.UserAgent(ctx), maxUserAgentLen),
	}
	if err := tokens.Insert(ctx, row); err != nil {
		return nil, nil, fmt.Errorf("lưu refresh token: %w", err)
	}
	return &Session{Token: access, Claims: claims, RefreshToken: raw, RefreshExpiresAt: row.ExpiresAt}, row, nil
}

// Logout là đăng xuất tốt nhất có thể (handler luôn trả 204): thu hồi family của refresh token và đưa jti của access
// token vào danh sách chặn. Mỗi bước lỗi chỉ được ghi log để bước kia vẫn chạy. Trả id tài khoản nhận ra được (từ access
// token hợp lệ hoặc refresh token), 0 nếu không nhận ra ai.
func (s *RefreshSessionService) Logout(ctx context.Context, typ auth.TokenType, accessToken, refreshToken string) uint {
	// Client ngắt kết nối giữa chừng (đóng tab) không được làm rollback việc thu hồi: người dùng tưởng đã đăng xuất mà
	// refresh token vẫn dùng được.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), logoutTimeout)
	defer cancel()
	var accountID uint
	if accessToken != "" {
		if claims, err := s.JWT.Parse(accessToken); err == nil && claims.Type == typ {
			accountID, _ = claims.AccountID() // Parse đã kiểm sub hợp lệ
			if err := s.Blacklist.Revoke(ctx, claims.ID, claims.ExpiresAt.Time); err != nil {
				slog.ErrorContext(ctx, "đăng xuất: không chặn được access token", "account_type", string(typ), "account_id", accountID, "error", err)
			}
		}
	}
	if refreshToken != "" {
		id, err := s.revokeFamilyOf(ctx, typ, refreshToken)
		if err != nil {
			slog.ErrorContext(ctx, "đăng xuất: không thu hồi được refresh token", "account_type", string(typ), "error", err)
		}
		if accountID == 0 {
			accountID = id
		}
	}
	return accountID
}

// revokeFamilyOf thu hồi family của refresh token thô; token không có / của loại tài khoản khác thì bỏ qua (0, nil).
func (s *RefreshSessionService) revokeFamilyOf(ctx context.Context, typ auth.TokenType, raw string) (uint, error) {
	var accountID uint
	err := s.Tokens.Transaction(ctx, func(tx *repository.RefreshTokenRepository) error {
		row, err := tx.FindForUpdate(ctx, auth.HashRefresh(raw))
		if errors.Is(err, repository.ErrNotFound) {
			return nil
		}
		if err != nil || row.AccountType != models.ActorType(typ) {
			return err
		}
		accountID = row.AccountID
		return tx.RevokeFamily(ctx, row.FamilyID, s.now())
	})
	return accountID, err
}

// accountState là phần của tài khoản mà refresh cần kiểm.
type accountState struct {
	name      string
	locked    bool
	changedAt *time.Time
}

// loadAccount đọc tài khoản theo loại; đã xóa / không có → repository.ErrNotFound.
func (s *RefreshSessionService) loadAccount(ctx context.Context, typ auth.TokenType, id uint) (*accountState, error) {
	if typ == auth.TokenCitizen {
		c, err := s.Citizens.FindByID(ctx, id)
		if err != nil {
			return nil, err
		}
		return &accountState{name: c.FullName, locked: c.Status == models.AccountLocked, changedAt: c.PasswordChangedAt}, nil
	}
	st, err := s.Staff.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return &accountState{name: st.FullName, locked: st.Status == models.AccountLocked, changedAt: st.PasswordChangedAt}, nil
}

func invalidRefresh() error { return apperr.Unauthorized(msgInvalidRefresh) }

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}
