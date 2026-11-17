package services

import (
	"context"
	"fmt"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// Lock khóa tài khoản (đã khóa thì không làm gì thêm); công dân đang đăng nhập bị 403 account_locked ở request kế tiếp.
func (s *CitizenAdminService) Lock(ctx context.Context, id uint) error {
	return s.setStatus(ctx, id, models.AccountLocked, models.ActionCitizenLock, "Khóa tài khoản công dân %s (CCCD %s)")
}

// Unlock mở khóa và thu hồi mọi token cấp trước đó: công dân phải đăng nhập lại. Đang hoạt động thì không làm gì.
func (s *CitizenAdminService) Unlock(ctx context.Context, id uint) error {
	return s.setStatus(ctx, id, models.AccountActive, models.ActionCitizenUnlock, "Mở khóa tài khoản công dân %s (CCCD %s)")
}

// setStatus đọc, so rồi ghi dưới khóa dòng: hai request khóa / mở khóa song song chạy tuần tự, request sau thấy trạng
// thái mới nên không ghi lặp và activity log khớp trạng thái cuối.
func (s *CitizenAdminService) setStatus(ctx context.Context, id uint, status models.AccountStatus, action, format string) error {
	var citizen *models.Citizen
	var changed bool
	var revokedAt *time.Time
	err := s.store.Transaction(ctx, func(tx *repository.CitizenStore) error {
		var err error
		if citizen, err = lockCitizen(ctx, tx, id); err != nil {
			return err
		}
		if citizen.Status == status {
			return nil
		}
		changed = true
		// Lấy mốc sau khi khóa dòng: mốc tính trước khi chờ khóa có thể cũ hơn password_changed_at vừa được ghi.
		revokedAt = revokedAtFor(status, s.now())
		return tx.Citizens.SetStatus(ctx, id, status, revokedAt)
	})
	if err != nil || !changed {
		return err
	}
	revokeAfterStatusChange(ctx, s.revoker, auth.TokenCitizen, id, revokedAt)
	s.log(ctx, action, citizen, format)
	return nil
}

// ResetPassword đặt mật khẩu do super admin nhập: tài khoản bị bắt đổi ở lần đăng nhập sau, mọi phiên cũ hết hiệu lực
// (password_changed_at). Mật khẩu không vào log.
func (s *CitizenAdminService) ResetPassword(ctx context.Context, id uint, req dto.ResetPasswordRequest) error {
	hash, err := hashAdminPassword(req.Password)
	if err != nil {
		return err
	}
	citizen, err := s.find(ctx, s.store, id)
	if err != nil {
		return err
	}
	// Cắt về micro giây như timestamptz: pwv của token phải khớp đúng mốc đọc lại từ DB.
	changedAt := s.now().Truncate(time.Microsecond)
	if err := s.store.Citizens.ResetPassword(ctx, id, hash, changedAt); err != nil {
		return notFoundAs(err, msgCitizenNotFound)
	}
	s.revoker.RevokeAll(ctx, auth.TokenCitizen, id, changedAt.UnixMicro())
	s.log(ctx, models.ActionCitizenPasswordReset, citizen, "Cấp lại mật khẩu cho công dân %s (CCCD %s)")
	return nil
}

// Delete xóa mềm công dân. Còn hồ sơ chưa trả kết quả → 409; hồ sơ đã đóng và thông báo được giữ lại.
func (s *CitizenAdminService) Delete(ctx context.Context, id uint) error {
	var citizen *models.Citizen
	err := s.store.Transaction(ctx, func(tx *repository.CitizenStore) error {
		var err error
		if citizen, err = lockCitizen(ctx, tx, id); err != nil {
			return err
		}
		open, err := tx.Applications.CountUnreturnedByCitizen(ctx, id)
		if err != nil {
			return err
		}
		if open > 0 {
			return apperr.Conflict(fmt.Sprintf("%s còn %d hồ sơ chưa trả kết quả: xử lý xong rồi mới xóa tài khoản", citizen.FullName, open))
		}
		return tx.Citizens.SoftDelete(ctx, id)
	})
	if err != nil {
		return err
	}
	s.revoker.RevokeAllNow(ctx, auth.TokenCitizen, id)
	s.log(ctx, models.ActionCitizenDelete, citizen, "Xóa tài khoản công dân %s (CCCD %s)")
	return nil
}
