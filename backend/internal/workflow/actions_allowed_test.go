package workflow_test

import (
	"slices"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/workflow"
)

// AllowedActions phải đúng là các thao tác mà Can cho qua, theo thứ tự cố định, với mọi người × trạng thái.
func TestAllowedActions_MatchesCanForEveryCombination(t *testing.T) {
	for _, c := range actorCases {
		for _, status := range allStatuses {
			for _, returned := range []bool{false, true} {
				state := c.state(status, returned)
				var want []workflow.Action
				for _, r := range rules {
					if r.want(c, status, returned) == nil {
						want = append(want, r.action)
					}
				}
				got := workflow.AllowedActions(c.actor, state)
				if !slices.Equal(got, want) {
					t.Errorf("%s / %s / returned=%v: AllowedActions = %v; muốn %v", c.name, status, returned, got, want)
				}
			}
		}
	}
}

func TestAllowedActions_Examples(t *testing.T) {
	citizen := workflow.CitizenActor(citizenID)
	state := workflow.State{Status: models.StatusSupplementRequired, DepartmentID: deptID, CitizenID: citizenID}
	if got := workflow.AllowedActions(citizen, state); !slices.Equal(got, []workflow.Action{workflow.Supplement}) {
		t.Errorf("công dân ở supplement_required: %v", got)
	}
	state.Status = models.StatusProcessing
	if got := workflow.AllowedActions(citizen, state); len(got) != 0 {
		t.Errorf("công dân ở processing: %v; muốn rỗng", got)
	}
}

func TestActionValuesMatchHistoryActions(t *testing.T) {
	pairs := map[workflow.Action]models.HistoryAction{
		workflow.Forward: models.ActionForward, workflow.RequestSupplement: models.ActionRequestSupplement,
		workflow.Supplement: models.ActionSupplement, workflow.Reject: models.ActionReject, workflow.Approve: models.ActionApprove,
		workflow.ReturnResult: models.ActionReturnResult, workflow.UploadResponse: models.ActionUploadResponse,
	}
	for a, h := range pairs {
		if string(a) != string(h) {
			t.Errorf("%q khác history action %q", a, h)
		}
	}
}
