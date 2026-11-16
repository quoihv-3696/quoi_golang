package workflow_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/workflow"
)

const (
	deptID       uint = 10
	otherDeptID  uint = 20
	holderDeptID uint = 30 // phòng của người khác đang giữ hồ sơ (đã chuyển sang phòng ban liên quan)
	citizenID    uint = 7
	assigneeID   uint = 100
)

var allStatuses = []models.StatusCode{models.StatusReceived, models.StatusProcessing, models.StatusSupplementRequired,
	models.StatusApproved, models.StatusRejected}

// actorCase là một loại người thao tác trong ma trận; assignee = chính là người đang giữ hồ sơ.
type actorCase struct {
	name     string
	actor    workflow.Actor
	assignee bool
}

func ptr(v uint) *uint { return &v }

// actorCases phủ mọi loại người: chủ hồ sơ, công dân khác, staff / manager / super admin (đang giữ hoặc không; manager
// cùng phòng hồ sơ, cùng phòng người đang giữ hoặc phòng khác), cán bộ chưa thuộc phòng nào.
var actorCases = []actorCase{
	{"công dân chủ hồ sơ", workflow.CitizenActor(citizenID), false},
	{"công dân khác", workflow.CitizenActor(citizenID + 1), false},
	{"staff đang giữ", workflow.StaffActor(assigneeID, models.RoleStaff, ptr(deptID)), true},
	{"staff không giữ cùng phòng", workflow.StaffActor(101, models.RoleStaff, ptr(deptID)), false},
	{"manager đang giữ", workflow.StaffActor(assigneeID, models.RoleManager, ptr(deptID)), true},
	{"manager cùng phòng không giữ", workflow.StaffActor(102, models.RoleManager, ptr(deptID)), false},
	{"manager phòng khác không giữ", workflow.StaffActor(103, models.RoleManager, ptr(otherDeptID)), false},
	{"manager đang giữ khác phòng", workflow.StaffActor(assigneeID, models.RoleManager, ptr(otherDeptID)), true},
	{"manager chưa thuộc phòng", workflow.StaffActor(104, models.RoleManager, nil), false},
	{"manager phòng người giữ không giữ", workflow.StaffActor(106, models.RoleManager, ptr(holderDeptID)), false},
	{"staff phòng người giữ không giữ", workflow.StaffActor(107, models.RoleStaff, ptr(holderDeptID)), false},
	{"super admin không giữ", workflow.StaffActor(105, models.RoleSuperAdmin, nil), false},
	{"super admin đang giữ", workflow.StaffActor(assigneeID, models.RoleSuperAdmin, nil), true},
}

func (c actorCase) state(status models.StatusCode, returned bool) workflow.State {
	s := workflow.State{Status: status, DepartmentID: deptID, CitizenID: citizenID, Returned: returned}
	if c.assignee {
		s.AssigneeID, s.AssigneeDepartmentID = ptr(assigneeID), c.actor.DepartmentID
	} else {
		s.AssigneeID, s.AssigneeDepartmentID = ptr(999), ptr(holderDeptID) // người khác (phòng holderDeptID) đang giữ
	}
	return s
}

// rule là bảng ERD của một thao tác, viết độc lập với code: tên các loại người được làm và các trạng thái hợp lệ
// (hồ sơ đã đóng thì chặn hết).
type rule struct {
	action   workflow.Action
	actors   []string
	statuses []models.StatusCode
}

var rules = []rule{
	{workflow.Forward, []string{"staff đang giữ", "manager đang giữ", "manager cùng phòng không giữ", "manager đang giữ khác phòng",
		"manager phòng người giữ không giữ", "super admin không giữ", "super admin đang giữ"}, allStatuses},
	{workflow.RequestSupplement, []string{"staff đang giữ", "manager đang giữ", "manager đang giữ khác phòng", "super admin đang giữ"},
		[]models.StatusCode{models.StatusReceived, models.StatusProcessing}},
	{workflow.Supplement, []string{"công dân chủ hồ sơ"}, []models.StatusCode{models.StatusSupplementRequired}},
	{workflow.Reject, []string{"staff đang giữ", "manager đang giữ", "manager đang giữ khác phòng", "super admin không giữ",
		"super admin đang giữ"}, []models.StatusCode{models.StatusReceived, models.StatusProcessing, models.StatusSupplementRequired}},
	{workflow.Approve, []string{"manager đang giữ", "manager đang giữ khác phòng", "super admin không giữ", "super admin đang giữ"},
		[]models.StatusCode{models.StatusReceived, models.StatusProcessing}},
	{workflow.ReturnResult, []string{"staff đang giữ", "manager đang giữ", "manager đang giữ khác phòng", "super admin đang giữ"},
		[]models.StatusCode{models.StatusApproved, models.StatusRejected}},
	{workflow.UploadResponse, []string{"staff đang giữ", "manager đang giữ", "manager đang giữ khác phòng", "super admin đang giữ"},
		[]models.StatusCode{models.StatusReceived, models.StatusProcessing, models.StatusSupplementRequired}},
}

func (r rule) want(c actorCase, status models.StatusCode, returned bool) error {
	switch {
	case !slices.Contains(r.actors, c.name):
		return workflow.ErrNotAllowed
	case returned || !slices.Contains(r.statuses, status):
		return workflow.ErrWrongState
	}
	return nil
}

func TestCan_FullMatrix(t *testing.T) {
	for _, r := range rules {
		for _, c := range actorCases {
			for _, status := range allStatuses {
				for _, returned := range []bool{false, true} {
					got := workflow.Can(c.actor, c.state(status, returned), r.action)
					if want := r.want(c, status, returned); !errors.Is(got, want) || (want == nil && got != nil) {
						t.Errorf("%s / %s / %s / returned=%v: Can = %v; muốn %v", r.action, c.name, status, returned, got, want)
					}
				}
			}
		}
	}
}

func TestCan_RuleTableNamesExistingActors(t *testing.T) {
	names := map[string]bool{}
	for _, c := range actorCases {
		names[c.name] = true
	}
	for _, r := range rules {
		for _, n := range r.actors {
			if !names[n] {
				t.Errorf("%s: loại người %q không có trong actorCases", r.action, n)
			}
		}
	}
}

func TestCan_UnassignedApplicationHasNoAssignee(t *testing.T) {
	staff := workflow.StaffActor(assigneeID, models.RoleStaff, ptr(deptID))
	state := workflow.State{Status: models.StatusProcessing, DepartmentID: deptID, CitizenID: citizenID}
	if err := workflow.Can(staff, state, workflow.RequestSupplement); !errors.Is(err, workflow.ErrNotAllowed) {
		t.Errorf("hồ sơ chưa giao: Can = %v; muốn ErrNotAllowed", err)
	}
	// Chưa giao thì không có phòng người giữ: manager phòng khác không được điều phối.
	other := workflow.StaffActor(106, models.RoleManager, ptr(holderDeptID))
	if err := workflow.Can(other, state, workflow.Forward); !errors.Is(err, workflow.ErrNotAllowed) {
		t.Errorf("hồ sơ chưa giao, manager phòng khác forward: Can = %v; muốn ErrNotAllowed", err)
	}
}

func TestCan_UnknownActionIsNotAllowed(t *testing.T) {
	admin := workflow.StaffActor(1, models.RoleSuperAdmin, nil)
	if err := workflow.Can(admin, workflow.State{Status: models.StatusProcessing}, workflow.Action("delete")); !errors.Is(err, workflow.ErrNotAllowed) {
		t.Errorf("thao tác lạ: Can = %v; muốn ErrNotAllowed", err)
	}
}
