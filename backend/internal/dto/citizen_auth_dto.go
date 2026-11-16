// Package dto là dữ liệu vào / ra của API (JSON) và chuyển đổi từ model, không chứa logic nghiệp vụ.
package dto

import (
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// DateLayout là định dạng ngày (ngày sinh...) trong API.
const DateLayout = "2006-01-02"

type RegisterCitizenRequest struct {
	CitizenIDNumber  string  `json:"citizen_id_number" example:"001090000123"`
	Password         string  `json:"password" example:"mat-khau-manh"`
	FullName         string  `json:"full_name" example:"Nguyễn Văn An"`
	DateOfBirth      string  `json:"date_of_birth" example:"1990-05-20"`
	Gender           string  `json:"gender" enums:"male,female,other" example:"male"`
	PermanentAddress string  `json:"permanent_address" example:"12 Lý Thường Kiệt, Hoàn Kiếm, Hà Nội"`
	Address          *string `json:"address,omitempty" example:"45 Nguyễn Trãi, Thanh Xuân, Hà Nội"`
	Phone            string  `json:"phone" example:"0912345678"`
	Email            string  `json:"email" example:"an.nguyen@example.com"`
}

type LoginCitizenRequest struct {
	CitizenIDNumber string `json:"citizen_id_number" example:"001090000123"`
	Password        string `json:"password" example:"mat-khau-manh"`
}

// CitizenResponse là thông tin công dân trả về client; không bao giờ chứa password_hash.
// must_change_password = true khi tài khoản do cán bộ tạo hộ / import: client cần dẫn tới bước đổi mật khẩu.
type CitizenResponse struct {
	ID                 uint       `json:"id" example:"1"`
	CitizenIDNumber    string     `json:"citizen_id_number" example:"001090000123"`
	FullName           string     `json:"full_name" example:"Nguyễn Văn An"`
	DateOfBirth        string     `json:"date_of_birth" example:"1990-05-20"`
	Gender             string     `json:"gender" example:"male"`
	PermanentAddress   string     `json:"permanent_address" example:"12 Lý Thường Kiệt, Hoàn Kiếm, Hà Nội"`
	Address            *string    `json:"address" example:"45 Nguyễn Trãi, Thanh Xuân, Hà Nội"`
	Phone              string     `json:"phone" example:"0912345678"`
	Email              string     `json:"email" example:"an.nguyen@example.com"`
	EmailNotifications bool       `json:"email_notifications" example:"true"`
	Status             string     `json:"status" example:"active"`
	MustChangePassword bool       `json:"must_change_password" example:"false"`
	LastLoginAt        *time.Time `json:"last_login_at"`
	CreatedAt          time.Time  `json:"created_at"`
}

// CitizenLoginResponse: access token cùng refresh token (cookie citizen_refresh, không có trong JSON).
// token trùng access_token, giữ cho client cũ (deprecated, sẽ bỏ khi frontend chuyển sang access_token).
type CitizenLoginResponse struct {
	AccessTokenResponse
	Token   string          `json:"token" example:"eyJhbGciOiJFZERTQSIsInR5cCI6IkpXVCJ9..."`
	Citizen CitizenResponse `json:"citizen"`
}

func NewCitizenResponse(c *models.Citizen) CitizenResponse {
	return CitizenResponse{
		ID:                 c.ID,
		CitizenIDNumber:    c.CitizenIDNumber,
		FullName:           c.FullName,
		DateOfBirth:        c.DateOfBirth.Format(DateLayout),
		Gender:             string(c.Gender),
		PermanentAddress:   c.PermanentAddress,
		Address:            c.Address,
		Phone:              c.Phone,
		Email:              c.Email,
		EmailNotifications: c.EmailNotifications,
		Status:             string(c.Status),
		MustChangePassword: c.MustChangePassword,
		LastLoginAt:        c.LastLoginAt,
		CreatedAt:          c.CreatedAt,
	}
}
