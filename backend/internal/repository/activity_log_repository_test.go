package repository_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

var logBase = time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)

// insertLog ghi một dòng log tạo lúc at, người thực hiện (typ, id, name); typ rỗng = không có người thực hiện.
func insertLog(t *testing.T, db *gorm.DB, action string, typ models.ActorType, id uint, name string, at time.Time) *models.ActivityLog {
	t.Helper()
	l := &models.ActivityLog{Action: action, Description: action, CreatedAt: at}
	if typ != "" {
		l.ActorType, l.ActorID, l.ActorName = &typ, &id, &name
	}
	if err := db.Create(l).Error; err != nil {
		t.Fatal(err)
	}
	return l
}

func logIDs(logs []models.ActivityLog) []uint {
	ids := make([]uint, len(logs))
	for i, l := range logs {
		ids[i] = l.ID
	}
	return ids
}

func equalIDs(a []uint, b ...uint) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestActivityLogRepository_ListFiltersNewestFirst(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewActivityLogRepository(db)
	ctx := context.Background()
	staffLogin := insertLog(t, db, models.ActionAuthLogin, models.ActorStaff, 7, "Trần Văn Nam", logBase)
	citizenLogin := insertLog(t, db, models.ActionAuthLogin, models.ActorCitizen, 7, "Nguyễn Văn An", logBase.Add(time.Hour))
	failed := insertLog(t, db, models.ActionAuthLoginFailed, "", 0, "", logBase.Add(2*time.Hour))
	staffLogout := insertLog(t, db, models.ActionAuthLogout, models.ActorStaff, 7, "Trần Văn Nam", logBase.Add(2*time.Hour))
	page := pagination.Page{Page: 1, Size: 20}

	cases := []struct {
		name   string
		filter repository.ActivityLogFilter
		want   []uint
	}{
		// Cùng created_at thì id lớn hơn (ghi sau) đứng trước.
		{"không lọc", repository.ActivityLogFilter{}, []uint{staffLogout.ID, failed.ID, citizenLogin.ID, staffLogin.ID}},
		{"action", repository.ActivityLogFilter{Action: models.ActionAuthLogin}, []uint{citizenLogin.ID, staffLogin.ID}},
		{"loại tài khoản", repository.ActivityLogFilter{ActorType: models.ActorStaff}, []uint{staffLogout.ID, staffLogin.ID}},
		// Công dân #7 và cán bộ #7 là hai người khác nhau: lọc theo id luôn đi kèm loại tài khoản.
		{"loại + id", repository.ActivityLogFilter{ActorType: models.ActorCitizen, ActorID: 7}, []uint{citizenLogin.ID}},
		{"tên, không phân biệt hoa thường", repository.ActivityLogFilter{ActorName: "văn nam"}, []uint{staffLogout.ID, staffLogin.ID}},
		{"from tính cả mốc", repository.ActivityLogFilter{From: logBase.Add(time.Hour)}, []uint{staffLogout.ID, failed.ID, citizenLogin.ID}},
		{"to không tính mốc", repository.ActivityLogFilter{To: logBase.Add(time.Hour)}, []uint{staffLogin.ID}},
	}
	for _, tc := range cases {
		logs, total, err := repo.List(ctx, tc.filter, page)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := logIDs(logs); !equalIDs(got, tc.want...) || total != int64(len(tc.want)) {
			t.Errorf("%s: ids = %v, total = %d; muốn %v", tc.name, got, total, tc.want)
		}
	}

	// Phân trang: total là tổng số dòng khớp, không phải số dòng của trang.
	logs, total, err := repo.List(ctx, repository.ActivityLogFilter{}, pagination.Page{Page: 2, Size: 3})
	if err != nil || total != 4 || !equalIDs(logIDs(logs), staffLogin.ID) {
		t.Errorf("trang 2 cỡ 3: ids = %v, total = %d, err = %v", logIDs(logs), total, err)
	}
}

// Ký tự đại diện của LIKE trong chuỗi tìm kiếm được so như chữ thường, không khớp mọi tên.
func TestActivityLogRepository_ActorNameSearchEscapesWildcards(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewActivityLogRepository(db)
	percent := insertLog(t, db, models.ActionAuthLogin, models.ActorStaff, 1, "Đạt 100%", logBase)
	underscore := insertLog(t, db, models.ActionAuthLogin, models.ActorStaff, 2, "an_nguyen", logBase)
	backslash := insertLog(t, db, models.ActionAuthLogin, models.ActorStaff, 3, `C:\An`, logBase)
	insertLog(t, db, models.ActionAuthLogin, models.ActorStaff, 4, "anxnguyen", logBase)

	for q, want := range map[string]uint{"%": percent.ID, "_": underscore.ID, `\`: backslash.ID} {
		logs, _, err := repo.List(context.Background(), repository.ActivityLogFilter{ActorName: q}, pagination.Page{Page: 1, Size: 20})
		if err != nil || !equalIDs(logIDs(logs), want) {
			t.Errorf("q = %q: ids = %v, err = %v; muốn đúng [%d]", q, logIDs(logs), err, want)
		}
	}
}

func TestActivityLogRepository_PurgeBeforeKeepsNewerRowsAndRecordsAudit(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewActivityLogRepository(db)
	cutoff := logBase
	insertLog(t, db, models.ActionAuthLogin, models.ActorStaff, 1, "A", cutoff.Add(-time.Microsecond))
	insertLog(t, db, models.ActionAuthLogin, models.ActorStaff, 1, "A", cutoff.Add(-24*time.Hour))
	atCutoff := insertLog(t, db, models.ActionAuthLogin, models.ActorStaff, 1, "A", cutoff)
	newer := insertLog(t, db, models.ActionAuthLogout, models.ActorStaff, 1, "A", cutoff.Add(time.Hour))

	var gotDeleted int64 = -1
	deleted, err := repo.PurgeBefore(context.Background(), cutoff, func(n int64) *models.ActivityLog {
		gotDeleted = n
		return &models.ActivityLog{Action: models.ActionActivityLogPurge, Description: "purge", CreatedAt: time.Now()}
	})
	if err != nil || deleted != 2 || gotDeleted != 2 {
		t.Fatalf("PurgeBefore = %d, %v (audit nhận %d); muốn xóa 2", deleted, err, gotDeleted)
	}
	var left []models.ActivityLog
	db.Order("id").Find(&left)
	if len(left) != 3 || left[0].ID != atCutoff.ID || left[1].ID != newer.ID || left[2].Action != models.ActionActivityLogPurge {
		t.Errorf("còn lại %+v; muốn dòng đúng mốc, dòng mới hơn và dòng purge", left)
	}
}

// Không ghi được dòng purge thì không xóa gì: lần xóa nào cũng phải để lại dấu vết.
func TestActivityLogRepository_PurgeRollsBackWhenAuditFails(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewActivityLogRepository(db)
	insertLog(t, db, models.ActionAuthLogin, models.ActorStaff, 1, "A", logBase.Add(-time.Hour))

	_, err := repo.PurgeBefore(context.Background(), logBase, func(int64) *models.ActivityLog {
		// action quá 50 ký tự: INSERT lỗi giữa transaction.
		return &models.ActivityLog{Action: strings.Repeat("x", 51), Description: "purge", CreatedAt: time.Now()}
	})
	if err == nil {
		t.Fatal("PurgeBefore phải báo lỗi khi không ghi được dòng purge")
	}
	var n int64
	db.Model(&models.ActivityLog{}).Count(&n)
	if n != 1 {
		t.Errorf("còn %d dòng; muốn 1 (lần xóa phải rollback)", n)
	}
}

// NameByID đọc cả tài khoản đã xóa mềm: tài khoản đã xóa vẫn đăng xuất được và log cần tên.
func TestAccountRepositories_NameByIDIncludesSoftDeleted(t *testing.T) {
	db := testutil.DB(t)
	ctx := context.Background()
	staff := createStaff(t, db, "da.xoa@dvc.local", nil)
	citizen := newCitizen("001090000555")
	if err := db.Create(citizen).Error; err != nil {
		t.Fatal(err)
	}
	db.Delete(staff)
	db.Delete(citizen)

	if name, err := repository.NewStaffAccountRepository(db).NameByID(ctx, staff.ID); err != nil || name != staff.FullName {
		t.Errorf("cán bộ đã xóa: %q, %v; muốn %q", name, err, staff.FullName)
	}
	if name, err := repository.NewCitizenRepository(db).NameByID(ctx, citizen.ID); err != nil || name != citizen.FullName {
		t.Errorf("công dân đã xóa: %q, %v; muốn %q", name, err, citizen.FullName)
	}
	if _, err := repository.NewStaffAccountRepository(db).NameByID(ctx, 999); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("id không tồn tại: err = %v; muốn ErrNotFound", err)
	}
}
