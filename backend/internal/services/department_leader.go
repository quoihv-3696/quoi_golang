package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// leaderChange là kết quả đổi trưởng phòng, để ghi activity log sau khi transaction commit.
type leaderChange struct {
	changed   bool
	leader    *models.StaffAccount // nil = bỏ trưởng phòng
	movedFrom *models.Department   // phòng cũ khi trưởng phòng mới được chuyển sang
	moved     bool
}

// changeLeader đặt (leaderID khác nil) hoặc bỏ trưởng phòng. Trưởng phòng phải là manager chưa xóa (sai → 422); đang
// làm trưởng phòng khác → 409; đang ở phòng khác → chuyển sang (kiểm như gỡ cán bộ). Không đổi gì thì trả changed=false.
func changeLeader(ctx context.Context, tx *repository.DepartmentStore, department *models.Department, leaderID *uint) (*leaderChange, error) {
	current := department.LeaderID
	if (current == nil && leaderID == nil) || (current != nil && leaderID != nil && *current == *leaderID) {
		return &leaderChange{}, nil
	}
	if leaderID == nil {
		department.LeaderID = nil
		return &leaderChange{changed: true}, tx.Departments.SetLeader(ctx, department.ID, nil)
	}
	leader, err := lockMember(ctx, tx, *leaderID, "leader_id")
	if err != nil {
		return nil, err
	}
	if leader.Role != models.RoleManager {
		return nil, apperr.Invalid("leader_id", "Trưởng phòng phải là tài khoản trưởng phòng (manager)")
	}
	if led, err := tx.Departments.LedBy(ctx, leader.ID); err == nil && led.ID != department.ID {
		return nil, apperr.Conflict(fmt.Sprintf("%s đang là trưởng phòng %s", leader.FullName, led.Name))
	} else if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return nil, err
	}
	joined := leader.DepartmentID == nil || *leader.DepartmentID != department.ID
	from, err := moveIntoDepartment(ctx, tx, leader, department)
	if err != nil {
		return nil, err
	}
	department.LeaderID = &leader.ID
	if err := tx.Departments.SetLeader(ctx, department.ID, &leader.ID); err != nil {
		return nil, conflictOnDuplicate(err)
	}
	return &leaderChange{changed: true, leader: leader, movedFrom: from, moved: joined}, nil
}

// describe là đoạn mô tả đổi trưởng phòng nối vào activity log của phòng ban.
func (c *leaderChange) describe() string {
	switch {
	case c == nil || !c.changed:
		return ""
	case c.leader == nil:
		return "; bỏ trưởng phòng"
	default:
		return "; trưởng phòng: " + c.leader.FullName
	}
}

// logMove ghi staff.assign khi trưởng phòng mới được thêm / chuyển vào phòng ban.
func (c *leaderChange) logMove(ctx context.Context, activity ActivityRecorder, department *models.Department) {
	if c == nil || !c.moved || c.leader == nil {
		return
	}
	activity.Log(ctx, ActivityEntry{Action: models.ActionStaffAssign, EntityType: models.EntityStaffAccount,
		EntityID: c.leader.ID, Description: movedDescription(c.leader, department, c.movedFrom)})
}
