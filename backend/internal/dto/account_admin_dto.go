package dto

// ResetPasswordRequest là mật khẩu mới do super admin nhập khi cấp lại: người dùng bị bắt đổi ở lần đăng nhập sau và
// mọi phiên cũ hết hiệu lực.
type ResetPasswordRequest struct {
	Password string `json:"password" example:"mat-khau-tam-thoi"`
}
