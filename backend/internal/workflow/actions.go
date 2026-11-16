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

// State là phần của hồ sơ mà quy tắc cần. DepartmentID là phòng chốt lúc nộp; AssigneeDepartmentID là phòng hiện tại
// của người đang giữ (nil khi chưa giao hoặc người giữ không thuộc phòng nào). Returned = đã trả kết quả cho công dân
// (hồ sơ đã đóng).
type State struct {
	Status               models.StatusCode
	AssigneeID           *uint
	AssigneeDepartmentID *uint
	DepartmentID         uint
	CitizenID            uint
	Returned             bool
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
		// Trưởng phòng điều phối được hồ sơ của phòng mình và hồ sơ đang nằm ở cán bộ phòng mình (đã chuyển sang phòng
		// ban liên quan): cả hai đều nằm trong phạm vi xem của manager.
		return assignee || superAdmin || managerOf(actor, &state.DepartmentID) || managerOf(actor, state.AssigneeDepartmentID)
	case RequestSupplement, ReturnResult, UploadResponse:
		return assignee
	case Reject:
		return assignee || superAdmin
	case Approve:
		return (assignee && actor.Role == models.RoleManager) || superAdmin
	}
	return false
}

// managerOf: actor là manager của phòng departmentID (nil = không có phòng, không ai là manager).
func managerOf(actor Actor, departmentID *uint) bool {
	return actor.Role == models.RoleManager && actor.DepartmentID != nil && departmentID != nil &&
		*actor.DepartmentID == *departmentID
}

func allowedStatus(status models.StatusCode, action Action) bool {
	switch action {
	case Forward:
		return true
	case UploadResponse:
		// Chỉ trước khi quyết định: sau duyệt / từ chối kết quả có thể đã tự trả qua email, tài liệu thêm sau sẽ không tới công dân.
		return slices.Contains([]models.StatusCode{models.StatusReceived, models.StatusProcessing, models.StatusSupplementRequired}, status)
	case RequestSupplement:
		return slices.Contains([]models.StatusCode{models.StatusReceived, models.StatusProcessing}, status)
	case Reject:
		// Cả khi đang chờ bổ sung: công dân không bổ sung thì hồ sơ không kẹt mãi.
		return slices.Contains([]models.StatusCode{models.StatusReceived, models.StatusProcessing, models.StatusSupplementRequired}, status)
	case Supplement:
		return status == models.StatusSupplementRequired
	case Approve:
		// Cả khi mới tiếp nhận: hồ sơ tự giao cho trưởng phòng (dịch vụ không có staff) duyệt được ngay.
		return slices.Contains([]models.StatusCode{models.StatusReceived, models.StatusProcessing}, status)
	case ReturnResult:
		return slices.Contains([]models.StatusCode{models.StatusApproved, models.StatusRejected}, status)
	}
	return false
}
