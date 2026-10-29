package dto

import (
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// DepartmentRequest là dữ liệu tạo / sửa phòng ban. PUT thay toàn bộ: leader_id null = bỏ trưởng phòng.
type DepartmentRequest struct {
	Code     string  `json:"code" example:"TPHT"`
	Name     string  `json:"name" example:"Phòng Tư pháp - Hộ tịch"`
	Address  *string `json:"address" example:"Tầng 1, UBND quận, 12 Lê Lợi" extensions:"x-nullable"`
	LeaderID *uint   `json:"leader_id" example:"2" extensions:"x-nullable"`
}

// UpdateDepartmentRequest là dữ liệu sửa phòng ban kèm updated_at đã đọc (khóa lạc quan): phòng ban đã bị sửa ở
// nơi khác sau lúc đọc thì 409, tránh ghi đè tên / trưởng phòng người khác vừa đổi.
type UpdateDepartmentRequest struct {
	DepartmentRequest
	UpdatedAt *time.Time `json:"updated_at" example:"2026-10-29T09:30:00.123456+07:00"`
}

// StaffRef là cán bộ được nhắc tới trong phòng ban (trưởng phòng).
type StaffRef struct {
	ID       uint   `json:"id" example:"2"`
	FullName string `json:"full_name" example:"Nguyễn Thị Hạnh"`
	Email    string `json:"email" example:"manager.tuphap@dvc.local"`
}

// DepartmentResponse là phòng ban kèm trưởng phòng (null = chưa có) và số cán bộ.
type DepartmentResponse struct {
	ID         uint      `json:"id" example:"1"`
	Code       string    `json:"code" example:"TPHT"`
	Name       string    `json:"name" example:"Phòng Tư pháp - Hộ tịch"`
	Address    *string   `json:"address" example:"Tầng 1, UBND quận, 12 Lê Lợi" extensions:"x-nullable"`
	Leader     *StaffRef `json:"leader" extensions:"x-nullable"`
	StaffCount int64     `json:"staff_count" example:"3"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func NewDepartmentResponse(row repository.DepartmentRow) DepartmentResponse {
	res := DepartmentResponse{ID: row.ID, Code: row.Code, Name: row.Name, Address: row.Address, StaffCount: row.StaffCount,
		UpdatedAt: row.UpdatedAt}
	if row.LeaderID != nil && row.LeaderName != nil {
		res.Leader = &StaffRef{ID: *row.LeaderID, FullName: *row.LeaderName, Email: deref(row.LeaderEmail)}
	}
	return res
}

// DepartmentListResponse cùng dạng pagination.List[DepartmentResponse] (swag không đọc được generic khác package).
type DepartmentListResponse struct {
	Data []DepartmentResponse `json:"data"`
	Meta pagination.Meta      `json:"meta"`
}

// AddDepartmentMemberRequest thêm (hoặc chuyển từ phòng khác sang) một cán bộ.
type AddDepartmentMemberRequest struct {
	StaffAccountID uint `json:"staff_account_id" example:"5"`
}

// DepartmentMemberResponse là thành viên phòng ban; open_applications = số hồ sơ chưa trả kết quả đang giữ.
type DepartmentMemberResponse struct {
	ID               uint   `json:"id" example:"5"`
	FullName         string `json:"full_name" example:"Trần Văn Nam"`
	Email            string `json:"email" example:"staff.tuphap1@dvc.local"`
	Role             string `json:"role" enums:"staff,manager" example:"staff"`
	Status           string `json:"status" enums:"active,locked" example:"active"`
	IsLeader         bool   `json:"is_leader" example:"false"`
	OpenApplications int64  `json:"open_applications" example:"2"`
}

func NewDepartmentMemberResponse(row repository.MemberRow) DepartmentMemberResponse {
	return DepartmentMemberResponse{ID: row.ID, FullName: row.FullName, Email: row.Email, Role: string(row.Role),
		Status: string(row.Status), IsLeader: row.IsLeader, OpenApplications: row.OpenApplications}
}

type DepartmentMemberListResponse struct {
	Data []DepartmentMemberResponse `json:"data"`
}

// StaffCandidateResponse là cán bộ có thể thêm vào phòng ban; department khác null = đang ở phòng khác (sẽ chuyển).
type StaffCandidateResponse struct {
	ID         uint           `json:"id" example:"7"`
	FullName   string         `json:"full_name" example:"Lê Thị Mai"`
	Email      string         `json:"email" example:"staff.tuphap2@dvc.local"`
	Role       string         `json:"role" enums:"staff,manager" example:"staff"`
	Status     string         `json:"status" enums:"active,locked" example:"active"`
	Department *DepartmentRef `json:"department" extensions:"x-nullable"`
}

func NewStaffCandidateResponse(row repository.CandidateRow) StaffCandidateResponse {
	res := StaffCandidateResponse{ID: row.ID, FullName: row.FullName, Email: row.Email, Role: string(row.Role),
		Status: string(row.Status)}
	if row.DepartmentID != nil {
		res.Department = &DepartmentRef{ID: *row.DepartmentID, Name: deref(row.DepartmentName)}
	}
	return res
}

type StaffCandidateListResponse struct {
	Data []StaffCandidateResponse `json:"data"`
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
