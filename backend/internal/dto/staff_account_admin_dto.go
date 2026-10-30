package dto

import (
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// CreateStaffAccountRequest là dữ liệu tạo cán bộ. department_id bắt buộc với staff / manager, phải null với super_admin.
type CreateStaffAccountRequest struct {
	Email        string  `json:"email" example:"staff.tuphap3@dvc.local"`
	Password     string  `json:"password" example:"mat-khau-tam-thoi"`
	FullName     string  `json:"full_name" example:"Lê Thị Mai"`
	Role         string  `json:"role" enums:"staff,manager,super_admin" example:"staff"`
	Phone        *string `json:"phone" example:"0912345678" extensions:"x-nullable"`
	Address      *string `json:"address" example:"12 Lê Lợi, Hà Nội" extensions:"x-nullable"`
	DepartmentID *uint   `json:"department_id" example:"1" extensions:"x-nullable"`
}

// UpdateStaffAccountRequest là dữ liệu sửa cán bộ (email không đổi được). PUT thay toàn bộ; đổi phòng ban theo đúng
// luật chuyển phòng của phase 07. updated_at bắt buộc: cán bộ bị sửa ở nơi khác sau lúc đọc thì 409.
type UpdateStaffAccountRequest struct {
	FullName     string     `json:"full_name" example:"Lê Thị Mai"`
	Role         string     `json:"role" enums:"staff,manager,super_admin" example:"manager"`
	Phone        *string    `json:"phone" example:"0912345678" extensions:"x-nullable"`
	Address      *string    `json:"address" example:"12 Lê Lợi, Hà Nội" extensions:"x-nullable"`
	DepartmentID *uint      `json:"department_id" example:"1" extensions:"x-nullable"`
	UpdatedAt    *time.Time `json:"updated_at" example:"2026-10-29T09:30:00.123456+07:00"`
}

// AdminStaffAccountResponse là cán bộ trong trang quản trị; không bao giờ chứa password_hash.
// is_leader = đang là trưởng phòng; open_applications = số hồ sơ chưa trả kết quả đang giữ.
type AdminStaffAccountResponse struct {
	ID                 uint           `json:"id" example:"5"`
	Email              string         `json:"email" example:"staff.tuphap1@dvc.local"`
	FullName           string         `json:"full_name" example:"Trần Văn Nam"`
	Phone              *string        `json:"phone" example:"0912345678" extensions:"x-nullable"`
	Address            *string        `json:"address" example:"12 Lê Lợi, Hà Nội" extensions:"x-nullable"`
	Role               string         `json:"role" enums:"staff,manager,super_admin" example:"staff"`
	Status             string         `json:"status" enums:"active,locked" example:"active"`
	MustChangePassword bool           `json:"must_change_password" example:"false"`
	Department         *DepartmentRef `json:"department" extensions:"x-nullable"`
	IsLeader           bool           `json:"is_leader" example:"false"`
	OpenApplications   int64          `json:"open_applications" example:"2"`
	LastLoginAt        *time.Time     `json:"last_login_at" extensions:"x-nullable"`
	CreatedAt          time.Time      `json:"created_at"`
	UpdatedAt          time.Time      `json:"updated_at"`
}

func NewAdminStaffAccountResponse(row repository.StaffAccountRow) AdminStaffAccountResponse {
	res := AdminStaffAccountResponse{ID: row.ID, Email: row.Email, FullName: row.FullName, Phone: row.Phone,
		Address: row.Address, Role: string(row.Role), Status: string(row.Status), MustChangePassword: row.MustChangePassword,
		IsLeader: row.IsLeader, OpenApplications: row.OpenApplications, LastLoginAt: row.LastLoginAt,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt}
	if row.DepartmentID != nil {
		res.Department = &DepartmentRef{ID: *row.DepartmentID, Name: deref(row.DepartmentName)}
	}
	return res
}

type AdminStaffAccountListResponse struct {
	Data []AdminStaffAccountResponse `json:"data"`
	Meta pagination.Meta             `json:"meta"`
}

// StaffAccountListQuery là bộ lọc danh sách cán bộ (query string), đã đọc nguyên văn: service kiểm giá trị.
type StaffAccountListQuery struct {
	Role         string
	Status       string
	DepartmentID uint
	Q            string
}
