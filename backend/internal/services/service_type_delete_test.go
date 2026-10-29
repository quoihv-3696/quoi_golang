package services_test

import (
	"context"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestServiceTypeDelete_BlockedByUnreturnedApplicationsThenDropsAssignees(t *testing.T) {
	f := newServiceTypeFixture(t)
	ctx := context.Background()
	row, err := f.svc.Create(ctx, f.request("CT-TT"))
	if err != nil {
		t.Fatal(err)
	}
	staff := testutil.Staff(t, f.db, "a@dvc.local", models.RoleStaff, &f.department.ID)
	testutil.Assign(t, f.db, staff.ID, row.ID)
	app := testutil.Application(t, f.db, &row.ServiceType, nil, false)

	err = f.svc.Delete(ctx, row.ID)
	if appErr := wantAppErr(t, err, 409); !strings.Contains(appErr.Message, "1 hồ sơ") {
		t.Errorf("thông báo %q phải nêu số hồ sơ", appErr.Message)
	}
	f.db.Model(app).Updates(map[string]any{"status": models.StatusApproved, "decided_at": app.SubmittedAt})
	wantAppErr(t, f.svc.Delete(ctx, row.ID), 409) // đã duyệt nhưng chưa trả vẫn là chưa đóng
	f.db.Model(app).Update("returned_at", app.SubmittedAt)

	if err := f.svc.Delete(ctx, row.ID); err != nil {
		t.Fatal(err)
	}
	svc := reload(t, f.db, &models.ServiceType{}, row.ID)
	var assignments int64
	f.db.Model(&models.ServiceAssignment{}).Where("service_type_id = ?", row.ID).Count(&assignments)
	if !svc.DeletedAt.Valid || assignments != 0 {
		t.Errorf("xóa dịch vụ: deleted %v, còn %d phân công; muốn xóa mềm và bỏ hết phụ trách", svc.DeletedAt.Valid, assignments)
	}
	if logCount(t, f.db, models.ActionServiceTypeDelete, row.ID) != 1 || logCount(t, f.db, models.ActionServiceUnassign, row.ID) != 1 {
		t.Error("xóa dịch vụ phải ghi service_type.delete và một service.unassign")
	}
	wantAppErr(t, f.svc.Delete(ctx, row.ID), 404)
}
