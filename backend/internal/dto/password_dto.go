package dto

type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password" example:"mat-khau-cu"`
	NewPassword     string `json:"new_password" example:"mat-khau-moi-manh"`
}

// TokenResponse là phiên mới sau khi đổi mật khẩu (access token + refresh token mới ở cookie): phiên cũ (mọi thiết bị)
// đã bị thu hồi. token trùng access_token, giữ cho client cũ (deprecated).
type TokenResponse struct {
	AccessTokenResponse
	Token string `json:"token" example:"eyJhbGciOiJFZERTQSIsInR5cCI6IkpXVCJ9..."`
}
