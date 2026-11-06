package repository_test

import (
	"context"
	"errors"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestApplicationRepository_UnseenCountAndMarkSeen(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	repo := repository.NewApplicationRepository(f.DB)
	ctx := context.Background()
	load := func() models.Application { // struct mới mỗi lần đọc: không giữ lại giá trị của lần trước
		var a models.Application
		if err := f.DB.First(&a, f.A1.ID).Error; err != nil {
			t.Fatal(err)
		}
		return a
	}
	count := func(s *models.StaffAccount) int64 {
		n, err := repo.CountUnseen(ctx, s.ID)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	// StaffA1 giữ A1, Returned (đã trả: không đếm), Deleted (đã xóa: không đếm); Moved đã chuyển đi.
	if got := count(f.StaffA1); got != 1 {
		t.Errorf("unseen của A1 = %d, muốn 1", got)
	}
	before := load()
	if err := repo.MarkSeen(ctx, f.StaffA2.ID, f.A1.ID); err != nil { // không phải người giữ: không đổi
		t.Fatal(err)
	}
	if got := count(f.StaffA1); got != 1 {
		t.Errorf("người khác đánh dấu làm đổi count: %d", got)
	}
	if err := repo.MarkSeen(ctx, f.StaffA1.ID, f.A1.ID); err != nil {
		t.Fatal(err)
	}
	seen := load()
	first := seen.AssigneeSeenAt
	if !seen.UpdatedAt.Equal(before.UpdatedAt) {
		t.Errorf("MarkSeen đổi updated_at: %v -> %v", before.UpdatedAt, seen.UpdatedAt)
	}
	if got := count(f.StaffA1); got != 0 || first == nil {
		t.Fatalf("sau khi xem: count = %d, seen_at = %v", got, first)
	}
	if err := repo.MarkSeen(ctx, f.StaffA1.ID, f.A1.ID); err != nil { // lặp lại: giữ nguyên lần đầu
		t.Fatal(err)
	}
	if again := load(); again.AssigneeSeenAt == nil || !again.AssigneeSeenAt.Equal(*first) {
		t.Errorf("gọi lại đổi seen_at: %v -> %v", first, again.AssigneeSeenAt)
	}
	status := load().Status // đặt lại "chưa xem" như nộp bổ sung / chuyển hồ sơ: cùng câu UPDATE, giữ trạng thái
	if ok, err := repo.UpdateStatusFields(ctx, f.A1.ID, status, status, map[string]any{"assignee_seen_at": nil}); err != nil || !ok {
		t.Fatalf("đặt lại chưa xem: ok = %v, err = %v", ok, err)
	}
	if got := count(f.StaffA1); got != 1 {
		t.Errorf("sau reset: count = %d, muốn 1", got)
	}
	if got := count(f.StaffB); got != 2 { // Moved, OtherB
		t.Errorf("unseen của B = %d, muốn 2", got)
	}
}

func TestApplicationRepository_FindAdminDetail(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	repo := repository.NewApplicationRepository(f.DB)
	ctx := context.Background()
	// Người nộp, dịch vụ, người giữ bị xóa mềm vẫn hiện tên.
	if err := f.DB.Delete(&models.Citizen{}, f.Moved.CitizenID).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.DB.Delete(f.StaffB).Error; err != nil {
		t.Fatal(err)
	}
	d, err := repo.FindAdminDetail(ctx, scopeActor(f.StaffA1), f.Moved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if d.CitizenName != "Công dân mẫu" || d.CitizenEmail == "" || d.CitizenIDNumber == "" || d.CitizenPhone == "" ||
		d.AssigneeName == nil || *d.AssigneeName != f.StaffB.FullName || d.ServiceName != f.SvcB.Name || d.DepartmentName != f.DeptB.Name {
		t.Errorf("detail = %+v", d)
	}
	if len(d.Histories) != 2 || d.StaffNames[f.StaffA1.ID] != f.StaffA1.FullName || d.StaffNames[f.StaffB.ID] != f.StaffB.FullName {
		t.Errorf("lịch sử %d dòng, tên %v", len(d.Histories), d.StaffNames)
	}
	for name, id := range map[string]uint{"ngoài phạm vi": f.OtherB.ID, "đã xóa": f.Deleted.ID} {
		if _, err := repo.FindAdminDetail(ctx, scopeActor(f.StaffA1), id); !errors.Is(err, repository.ErrNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestApplicationRepository_SoftDeleteKeepsChildren(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	repo := repository.NewApplicationRepository(f.DB)
	if err := repo.SoftDelete(context.Background(), f.Returned.ID); err != nil {
		t.Fatal(err)
	}
	var n int64
	if err := f.DB.Model(&models.ApplicationHistory{}).Where("application_id = ?", f.Returned.ID).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("lịch sử còn %d dòng, muốn 2", n)
	}
	if _, err := repo.FindInScope(context.Background(), scopeActor(f.Super), f.Returned.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("sau xóa mềm: %v", err)
	}
}
