package services

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// citizenUpdate là một lần sửa thông tin cá nhân công dân, dùng chung cho super admin (PUT /admin/citizens/:id) và
// chính công dân (PUT /me/profile).
type citizenUpdate struct {
	id  uint
	req dto.UpdateCitizenRequest
	// rejected là lỗi theo trường nơi gọi tự phát hiện (vd. công dân cố đổi CCCD), báo cùng lúc với lỗi dữ liệu.
	rejected map[string]string
	// staleMsg là thông báo khi updated_at gửi lên không khớp bản đang lưu (409 stale_update).
	staleMsg string
}

// updateCitizen kiểm dữ liệu, khóa hàng công dân, so updated_at (khóa lạc quan), kiểm trùng email / SĐT rồi lưu.
// CCCD, mật khẩu, trạng thái không đổi ở đây.
func updateCitizen(ctx context.Context, store *repository.CitizenStore, u citizenUpdate, now time.Time) (*models.Citizen, error) {
	in := dto.RegisterCitizenRequest{FullName: u.req.FullName, DateOfBirth: u.req.DateOfBirth, Gender: u.req.Gender,
		PermanentAddress: u.req.PermanentAddress, Address: u.req.Address, Phone: u.req.Phone, Email: u.req.Email}
	normalizeRegister(&in)
	fields, dob := validateCitizenProfile(in, now)
	maps.Copy(fields, u.rejected)
	if len(fields) > 0 {
		return nil, apperr.Validation(fields)
	}
	if u.req.UpdatedAt == nil {
		return nil, apperr.Invalid("updated_at", msgMissingUpdatedAt)
	}
	var citizen *models.Citizen
	err := store.Transaction(ctx, func(tx *repository.CitizenStore) error {
		var err error
		if citizen, err = lockCitizen(ctx, tx, u.id); err != nil {
			return err
		}
		if !sameInstant(citizen.UpdatedAt, *u.req.UpdatedAt) {
			return apperr.Stale(u.staleMsg)
		}
		taken, err := tx.Citizens.TakenContactsByOthers(ctx, in.Email, in.Phone, u.id)
		if err != nil {
			return err
		}
		if err := takenContactsError(taken); err != nil {
			return err
		}
		citizen.FullName, citizen.DateOfBirth, citizen.Gender = in.FullName, dob, models.Gender(in.Gender)
		citizen.PermanentAddress, citizen.Address, citizen.Phone, citizen.Email = in.PermanentAddress, in.Address, in.Phone, in.Email
		if err := tx.Citizens.UpdateProfile(ctx, citizen); err != nil {
			return err
		}
		// Đọc lại trong transaction: trả đúng bản DB lưu (updated_at micro giây, client gửi lại khi sửa tiếp); đọc lỗi
		// thì rollback, không có lỗi nào xảy ra sau khi đã lưu.
		citizen, err = tx.Citizens.FindByID(ctx, u.id)
		return err
	})
	if errors.Is(err, repository.ErrDuplicate) {
		// Request khác vừa dùng email / SĐT này sau lúc kiểm: unique index đã chặn, transaction đã rollback (không
		// truy vấn tiếp trong đó được). Kiểm lại ngoài transaction để báo đúng ô.
		return nil, recheckTakenContacts(ctx, store, in.Email, in.Phone, u.id)
	}
	return citizen, err
}

// msgContactJustTaken: unique index chặn nhưng lúc kiểm lại không còn ai giữ email / SĐT đó (bên kia vừa đổi / xóa).
const msgContactJustTaken = "Email hoặc số điện thoại vừa được dùng cho tài khoản khác, vui lòng thử lại"

// recheckTakenContacts trả 409 theo ô email / SĐT đang thuộc tài khoản khác; không còn ai giữ thì 409 chung để người
// dùng gửi lại.
func recheckTakenContacts(ctx context.Context, store *repository.CitizenStore, email, phone string, id uint) error {
	taken, err := store.Citizens.TakenContactsByOthers(ctx, email, phone, id)
	if err != nil {
		return err
	}
	if err := takenContactsError(taken); err != nil {
		return err
	}
	return apperr.Conflict(msgContactJustTaken)
}

func lockCitizen(ctx context.Context, tx *repository.CitizenStore, id uint) (*models.Citizen, error) {
	citizen, err := tx.Citizens.Lock(ctx, id)
	return citizen, notFoundAs(err, msgCitizenNotFound)
}

// logCitizen ghi activity log sau khi thao tác đã xong; format nhận họ tên và CCCD đã che (không ghi mật khẩu, không
// ghi số CCCD đầy đủ — ERD activity_logs.description; tra đúng người qua entity_id).
func logCitizen(ctx context.Context, activity ActivityRecorder, action string, c *models.Citizen, format string) {
	activity.Log(ctx, ActivityEntry{Action: action, EntityType: models.EntityCitizen, EntityID: c.ID,
		Description: fmt.Sprintf(format, c.FullName, maskCitizenID(c.CitizenIDNumber))})
}
