package testutil

import (
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// AdminScope là một tổ chức nhỏ cho test phạm vi hồ sơ phía cán bộ: phòng A (quản lý + 2 cán bộ), phòng B (1 cán bộ),
// super admin, quản lý chưa thuộc phòng, và các hồ sơ đã chuyển qua lại giữa họ bằng dòng lịch sử.
//
// Mỗi người thấy (ApplicationScope):
//
//	super admin : mọi hồ sơ trừ Deleted
//	MgrA        : A1, A2, Unassigned, Returned (phòng A), MgrHeld (tôi giữ)
//	StaffA1     : A1, Returned (đang giữ), Moved (đã chuyển đi)
//	StaffA2     : A2
//	StaffB      : Moved (đang giữ), OtherB, MgrHeld (đã chuyển đi)
//	MgrNoDept   : không hồ sơ nào
type AdminScope struct {
	DB                                                            *gorm.DB
	DeptA, DeptB                                                  *models.Department
	Super, MgrA, StaffA1, StaffA2, StaffB, MgrNoDept              *models.StaffAccount
	SvcA, SvcB                                                    *models.ServiceType
	A1, A2, Unassigned, Moved, OtherB, MgrHeld, Returned, Deleted *models.Application
	Base                                                          time.Time // hồ sơ i nộp lúc Base + i giờ
}

// NewAdminScope dựng tổ chức và hồ sơ trên db (đã xóa sạch).
func NewAdminScope(t *testing.T, db *gorm.DB) *AdminScope {
	t.Helper()
	f := &AdminScope{DB: db, Base: time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC)}
	f.DeptA, f.DeptB = Department(t, db, "A"), Department(t, db, "B")
	f.Super = Staff(t, db, "super@dvc.local", models.RoleSuperAdmin, nil)
	f.MgrA = Staff(t, db, "mgr-a@dvc.local", models.RoleManager, &f.DeptA.ID)
	f.StaffA1 = Staff(t, db, "a1@dvc.local", models.RoleStaff, &f.DeptA.ID)
	f.StaffA2 = Staff(t, db, "a2@dvc.local", models.RoleStaff, &f.DeptA.ID)
	f.StaffB = Staff(t, db, "b@dvc.local", models.RoleStaff, &f.DeptB.ID)
	f.MgrNoDept = Staff(t, db, "mgr-none@dvc.local", models.RoleManager, nil)
	f.SvcA, f.SvcB = ServiceType(t, db, "SA", f.DeptA.ID), ServiceType(t, db, "SB", f.DeptB.ID)

	app := func(i int, svc *models.ServiceType, holder *models.StaffAccount) *models.Application {
		var id *uint
		if holder != nil {
			v := holder.ID // bản sao: Updates về sau ghi đè qua con trỏ AssigneeID, không được làm đổi ID của cán bộ
			id = &v
		}
		a := Application(t, db, svc, id, false)
		at := f.Base.Add(time.Duration(i) * time.Hour)
		if err := db.Model(a).Update("submitted_at", at).Error; err != nil {
			t.Fatal(err)
		}
		a.SubmittedAt = at
		History(t, db, a, nil, id, models.ActionSubmit, at)
		return a
	}
	fwd := func(a *models.Application, from, to *models.StaffAccount, after time.Duration) {
		History(t, db, a, &from.ID, &to.ID, models.ActionForward, a.SubmittedAt.Add(after))
	}
	f.A1, f.A2, f.Unassigned = app(1, f.SvcA, f.StaffA1), app(2, f.SvcA, f.StaffA2), app(3, f.SvcA, nil)
	f.Moved = app(4, f.SvcB, f.StaffA1)
	fwd(f.Moved, f.StaffA1, f.StaffB, time.Hour)
	f.OtherB = app(5, f.SvcB, f.StaffB)
	f.MgrHeld = app(6, f.SvcB, f.StaffB)
	fwd(f.MgrHeld, f.StaffB, f.MgrA, 30*time.Minute)
	f.Returned = app(7, f.SvcA, f.StaffA1)
	History(t, db, f.Returned, &f.StaffA1.ID, nil, models.ActionReturnResult, f.Returned.SubmittedAt.Add(time.Hour))
	f.Deleted = app(8, f.SvcA, f.StaffA1)
	// Chuyển người giữ sau khi seed lịch sử: Moved sang StaffB, MgrHeld sang MgrA, Returned đã trả kết quả, Deleted xóa mềm.
	now := time.Now()
	for _, u := range []struct {
		a       *models.Application
		changes map[string]any
	}{{f.Moved, map[string]any{"assignee_id": f.StaffB.ID}}, {f.MgrHeld, map[string]any{"assignee_id": f.MgrA.ID}},
		{f.Returned, map[string]any{"status": models.StatusApproved, "decided_at": now, "returned_at": now}}} {
		if err := db.Model(u.a).Updates(u.changes).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Delete(f.Deleted).Error; err != nil {
		t.Fatal(err)
	}
	return f
}
