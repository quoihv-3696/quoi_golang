package dto

type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password" example:"mat-khau-cu"`
	NewPassword     string `json:"new_password" example:"mat-khau-moi-manh"`
}
