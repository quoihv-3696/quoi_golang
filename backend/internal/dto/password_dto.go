package dto

import "time"

type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password" example:"mat-khau-cu"`
	NewPassword     string `json:"new_password" example:"mat-khau-moi-manh"`
}

// TokenResponse là token mới sau khi đổi mật khẩu: token cũ (mọi thiết bị) đã bị thu hồi.
type TokenResponse struct {
	Token     string    `json:"token" example:"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."`
	ExpiresAt time.Time `json:"expires_at"`
}
