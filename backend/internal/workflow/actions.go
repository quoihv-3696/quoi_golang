// Package workflow là bảng thao tác trên hồ sơ (docs/database-erd.md mục 4, "Luồng xử lý hồ sơ"): ai được làm gì ở
// trạng thái nào. Hàm thuần, không đụng DB: service dựng Actor và State từ dữ liệu đã đọc (trong transaction đã khóa
// dòng hồ sơ nếu sắp ghi) rồi hỏi Can / AllowedActions.
package workflow

import (
	"errors"
	"slices"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// Action là một thao tác trên hồ sơ; giá trị trùng models.HistoryAction để ghi thẳng vào lịch sử.
type Action string

const (
	Forward           Action = Action(models.ActionForward)
	RequestSupplement Action = Action(models.ActionRequestSupplement)
	Supplement        Action = Action(models.ActionSupplement)
	Reject            Action = Action(models.ActionReject)
	Approve           Action = Action(models.ActionApprove)
	ReturnResult      Action = Action(models.ActionReturnResult)
	UploadResponse    Action = Action(models.ActionUploadResponse)
)

// allActions theo thứ tự hiển thị của AllowedActions.
var allActions = []Action{Forward, RequestSupplement, Supplement, Reject, Approve, ReturnResult, UploadResponse}

var (
	// ErrNotAllowed: người này không bao giờ được làm thao tác này trên hồ sơ (sai người, sai phòng, sai vai trò).
	// Service đổi thành 404 với công dân (không lộ hồ sơ) và 403 với cán bộ.
	ErrNotAllowed = errors.New("không được phép thao tác trên hồ sơ này")
	// ErrWrongState: người này được làm thao tác nhưng trạng thái hồ sơ không cho (hoặc hồ sơ đã đóng) → 409.
	ErrWrongState = errors.New("trạng thái hồ sơ không cho phép thao tác này")
)

// Actor là người thao tác: công dân (ID là id công dân) hoặc cán bộ (ID, vai trò, phòng ban đang thuộc).
type Actor struct {
	Citizen      bool
	ID           uint
	Role         models.StaffRole
	DepartmentID *uint
}

func CitizenActor(id uint) Actor { return Actor{Citizen: true, ID: id} }

func StaffActor(id uint, role models.StaffRole, departmentID *uint) Actor {
	return Actor{ID: id, Role: role, DepartmentID: departmentID}
}

// State là phần của hồ sơ mà quy tắc cần. Returned = đã trả kết quả cho công dân (hồ sơ đã đóng).
type State struct {
	Status       models.StatusCode
	AssigneeID   *uint
	DepartmentID uint
	CitizenID    uint
	Returned     bool
}

// Can trả nil nếu actor được làm action trên hồ sơ ở state. Kiểm người trước (ErrNotAllowed) rồi mới kiểm trạng thái
// (ErrWrongState), nên người không liên quan không dò được trạng thái hồ sơ qua mã lỗi. Hồ sơ đã đóng chặn mọi thao tác.
func Can(actor Actor, state State, action Action) error {
	if !allowedActor(actor, state, action) {
		return ErrNotAllowed
	}
	if state.Returned || !allowedStatus(state.Status, action) {
		return ErrWrongState
	}
	return nil
}

// AllowedActions là các thao tác actor làm được ngay lúc này (cả người lẫn trạng thái đều khớp).
func AllowedActions(actor Actor, state State) []Action {
	var out []Action
	for _, a := range allActions {
		if Can(actor, state, a) == nil {
			out = append(out, a)
		}
	}
	return out
}

func allowedActor(actor Actor, state State, action Action) bool {
	if actor.Citizen {
		return action == Supplement && actor.ID == state.CitizenID
	}
	assignee := state.AssigneeID != nil && *state.AssigneeID == actor.ID
	superAdmin := actor.Role == models.RoleSuperAdmin
	switch action {
	case Forward:
		deptManager := actor.Role == models.RoleManager && actor.DepartmentID != nil && *actor.DepartmentID == state.DepartmentID
		return assignee || deptManager || superAdmin
	case RequestSupplement, ReturnResult, UploadResponse:
		return assignee
	case Reject:
		return assignee || superAdmin
	case Approve:
		return (assignee && actor.Role == models.RoleManager) || superAdmin
	}
	return false
}

func allowedStatus(status models.StatusCode, action Action) bool {
	switch action {
	case Forward, UploadResponse:
		return true
	case RequestSupplement, Reject:
		return slices.Contains([]models.StatusCode{models.StatusReceived, models.StatusProcessing}, status)
	case Supplement:
		return status == models.StatusSupplementRequired
	case Approve:
		return status == models.StatusProcessing
	case ReturnResult:
		return slices.Contains([]models.StatusCode{models.StatusApproved, models.StatusRejected}, status)
	}
	return false
}
