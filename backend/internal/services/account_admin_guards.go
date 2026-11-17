package services

import (
	"context"
	"fmt"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// Các bước dùng chung cho super admin quản lý tài khoản công dân và cán bộ.

const (
	msgCitizenNotFound     = "Không tìm thấy công dân"
	msgStaffNotFound       = "Không tìm thấy cán bộ"
	msgCitizenChanged      = "Công dân vừa được sửa ở nơi khác, vui lòng tải lại trang rồi sửa lại"
	msgStaffChanged        = "Cán bộ vừa được sửa ở nơi khác, vui lòng tải lại trang rồi sửa lại"
	msgMissingUpdatedAt    = "Thiếu thời điểm đã đọc tài khoản, vui lòng tải lại trang"
	msgSelfLock            = "Không thể tự khóa tài khoản của mình"
	msgSelfDelete          = "Không thể tự xóa tài khoản của mình"
	msgSelfChangeRole      = "Không thể tự đổi vai trò của mình"
	msgSelfResetPassword   = "Không thể tự cấp lại mật khẩu cho mình: hãy đổi ở trang Đổi mật khẩu"
	msgLastSuperAdmin      = "Phải còn ít nhất một super admin đang hoạt động: không khóa, xóa hoặc hạ vai trò super admin cuối cùng"
	msgStaffMovedMeanwhile = "Cán bộ vừa được đổi phòng ban ở nơi khác, vui lòng thử lại"
)

// validateAccountStatus kiểm tham số lọc status (rỗng = không lọc).
func validateAccountStatus(status string) error {
	switch models.AccountStatus(status) {
	case "", models.AccountActive, models.AccountLocked:
		return nil
	}
	return apperr.Invalid("status", "Trạng thái phải là active hoặc locked")
}

// revokedAtFor trả mốc thu hồi token khi đổi trạng thái: mở khóa thu hồi mọi token cấp trước lúc khóa (người dùng đăng
// nhập lại, kẻ giữ token lúc bị khóa vì nghi lộ không dùng lại được); khóa thì không cần vì middleware đã chặn tài
// khoản bị khóa (403 account_locked) mà vẫn báo được lý do. Cắt về micro giây như timestamptz (claim pwv, D22).
func revokedAtFor(status models.AccountStatus, now time.Time) *time.Time {
	if status != models.AccountActive {
		return nil
	}
	at := now.Truncate(time.Microsecond)
	return &at
}

// hashAdminPassword kiểm mật khẩu do super admin nhập (422 ở ô password) rồi băm.
func hashAdminPassword(password string) (string, error) {
	if reason := auth.ValidatePassword(password); reason != "" {
		return "", apperr.Invalid("password", reason)
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return "", fmt.Errorf("hash mật khẩu: %w", err)
	}
	return hash, nil
}

// revokeAfterStatusChange thu hồi mọi phiên sau khi khóa / mở khóa. Mở khóa ghi password_changed_at = revokedAt (cũng là
// pwv của token cấp sau đó) nên mốc thu hồi chính là revokedAt; khóa không ghi mốc (revokedAt nil) nên lấy lúc này.
func revokeAfterStatusChange(ctx context.Context, revoker *AccountSessionRevoker, typ auth.TokenType, id uint, revokedAt *time.Time) {
	if revokedAt != nil {
		revoker.RevokeAll(ctx, typ, id, revokedAt.UnixMicro())
		return
	}
	revoker.RevokeAllNow(ctx, typ, id)
}
