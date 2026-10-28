package services_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

var vietnam = time.FixedZone("UTC+7", 7*60*60)

// vietnamDay là 00:00 giờ Việt Nam của ngày hôm nay lệch days ngày.
func vietnamDay(days int) time.Time {
	y, m, d := time.Now().In(vietnam).Date()
	return time.Date(y, m, d+days, 0, 0, 0, 0, vietnam)
}

// activityLogs đọc toàn bộ log theo thứ tự ghi.
func activityLogs(t *testing.T, db *gorm.DB) []models.ActivityLog {
	t.Helper()
	var logs []models.ActivityLog
	if err := db.Order("id").Find(&logs).Error; err != nil {
		t.Fatal(err)
	}
	return logs
}

func newActivityService(t *testing.T) (*gorm.DB, *services.ActivityLogService) {
	t.Helper()
	db := testutil.DB(t)
	return db, services.NewActivityLogService(repository.NewActivityLogRepository(db))
}

func TestActivityLog_LogTakesActorAndIPFromContext(t *testing.T) {
	db, svc := newActivityService(t)
	ctx := auth.WithClientIP(context.Background(), "203.0.113.7")
	actor := auth.WithActor(ctx, auth.Actor{Type: models.ActorStaff, ID: 4, Name: "Trần Văn Nam"})

	svc.Log(actor, services.ActivityEntry{Action: models.ActionAuthPasswordChange, EntityType: models.EntityStaffAccount, EntityID: 4, Description: "d"})
	// Actor tường minh thắng actor trong ctx (đăng nhập / đăng xuất).
	svc.Log(actor, services.ActivityEntry{Action: models.ActionAuthLogin, Description: "d",
		Actor: &services.ActivityActor{Type: models.ActorCitizen, ID: 9, Name: strings.Repeat("Á", 300)}})
	// Không có actor ở đâu cả (đăng nhập sai) → để trống; entity rỗng → NULL.
	svc.Log(ctx, services.ActivityEntry{Action: models.ActionAuthLoginFailed, Description: "d"})

	logs := activityLogs(t, db)
	if len(logs) != 3 {
		t.Fatalf("có %d dòng, muốn 3", len(logs))
	}
	fromCtx, explicit, none := logs[0], logs[1], logs[2]
	if *fromCtx.ActorType != models.ActorStaff || *fromCtx.ActorID != 4 || *fromCtx.ActorName != "Trần Văn Nam" ||
		*fromCtx.IPAddress != "203.0.113.7" || *fromCtx.EntityType != models.EntityStaffAccount || *fromCtx.EntityID != 4 {
		t.Errorf("actor từ ctx: %+v", fromCtx)
	}
	if *explicit.ActorType != models.ActorCitizen || *explicit.ActorID != 9 || len([]rune(*explicit.ActorName)) != 255 {
		t.Errorf("actor tường minh (tên cắt còn 255 ký tự): type %v id %v tên %d ký tự", *explicit.ActorType, *explicit.ActorID,
			len([]rune(*explicit.ActorName)))
	}
	if none.ActorType != nil || none.ActorID != nil || none.ActorName != nil || none.EntityType != nil || none.EntityID != nil {
		t.Errorf("không có actor / entity phải là NULL: %+v", none)
	}
}

// Client ngắt kết nối (ctx bị hủy) sau khi thao tác đã xong thì log vẫn được ghi.
func TestActivityLog_LogSurvivesCanceledRequest(t *testing.T) {
	db, svc := newActivityService(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	svc.Log(ctx, services.ActivityEntry{Action: models.ActionAuthLogout, Description: "d"})
	if n := len(activityLogs(t, db)); n != 1 {
		t.Errorf("có %d dòng; muốn 1", n)
	}
}

// DB lỗi: Log không panic, không trả lỗi cho nghiệp vụ, chỉ ghi ERROR log kèm action.
func TestActivityLog_LogFailureOnlyWritesErrorLog(t *testing.T) {
	broken, err := gorm.Open(postgres.Open(testutil.DSN()), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := broken.DB()
	_ = sqlDB.Close()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	services.NewActivityLogService(repository.NewActivityLogRepository(broken)).
		Log(context.Background(), services.ActivityEntry{Action: models.ActionAuthLogin, Description: "d"})
	if out := buf.String(); !strings.Contains(out, `"level":"ERROR"`) || !strings.Contains(out, models.ActionAuthLogin) {
		t.Errorf("log = %s; muốn một dòng ERROR có action", out)
	}
}

func TestActivityLog_ListValidatesQuery(t *testing.T) {
	_, svc := newActivityService(t)
	page := pagination.Page{Page: 1, Size: 20}
	cases := []struct {
		q     dto.ActivityLogListQuery
		field string
	}{
		{dto.ActivityLogListQuery{ActorType: "robot"}, "actor_type"},
		{dto.ActivityLogListQuery{ActorID: "0"}, "actor_id"},
		{dto.ActivityLogListQuery{ActorID: "-3"}, "actor_id"},
		{dto.ActivityLogListQuery{ActorID: "9223372036854775808"}, "actor_id"}, // vượt bigint
		// ID công dân và cán bộ đánh số riêng: thiếu actor_type thì công dân #5 lẫn với cán bộ #5.
		{dto.ActivityLogListQuery{ActorID: "5"}, "actor_id"},
		{dto.ActivityLogListQuery{ActorID: "5", ActorType: " "}, "actor_id"},
		{dto.ActivityLogListQuery{Action: strings.Repeat("a", 51)}, "action"},
		{dto.ActivityLogListQuery{EntityType: strings.Repeat("a", 51)}, "entity_type"},
		{dto.ActivityLogListQuery{Q: strings.Repeat("ă", 256)}, "q"},
		// Postgres không nhận NUL / UTF-8 sai làm tham số: phải là 422 chứ không để DB lỗi thành 500.
		{dto.ActivityLogListQuery{Q: "an\x00"}, "q"},
		{dto.ActivityLogListQuery{Action: "auth.\xff"}, "action"},
		{dto.ActivityLogListQuery{EntityType: "staff\x00"}, "entity_type"},
		{dto.ActivityLogListQuery{From: "2026-13-01"}, "from"},
		{dto.ActivityLogListQuery{To: "28/10/2026"}, "to"},
		{dto.ActivityLogListQuery{From: "2026-10-02", To: "2026-10-01"}, "to"},
	}
	for _, tc := range cases {
		_, _, err := svc.List(context.Background(), tc.q, page)
		if appErr := wantAppErr(t, err, 422); appErr.Fields[tc.field] == "" {
			t.Errorf("%+v: fields = %v; muốn lỗi ở %q", tc.q, appErr.Fields, tc.field)
		}
	}
	if _, _, err := svc.List(context.Background(), dto.ActivityLogListQuery{From: "2026-10-01", To: "2026-10-01",
		ActorType: "citizen", ActorID: "12"}, page); err != nil {
		t.Errorf("bộ lọc hợp lệ (from = to): %v", err)
	}
}

// from / to là ngày giờ Việt Nam: 23:30 ngày to vẫn tính, 00:30 hôm sau thì không (theo UTC thì hai mốc cùng ngày).
func TestActivityLog_ListDatesUseVietnamTime(t *testing.T) {
	db, svc := newActivityService(t)
	day := time.Date(2026, 10, 1, 0, 0, 0, 0, vietnam)
	for _, at := range []time.Time{day.Add(-30 * time.Minute), day.Add(30 * time.Minute), day.Add(23*time.Hour + 30*time.Minute),
		day.Add(24*time.Hour + 30*time.Minute)} {
		db.Create(&models.ActivityLog{Action: models.ActionAuthLogin, Description: at.String(), CreatedAt: at})
	}
	logs, total, err := svc.List(context.Background(), dto.ActivityLogListQuery{From: "2026-10-01", To: "2026-10-01"},
		pagination.Page{Page: 1, Size: 20})
	if err != nil || total != 2 || !logs[0].CreatedAt.Equal(day.Add(23*time.Hour+30*time.Minute)) || !logs[1].CreatedAt.Equal(day.Add(30*time.Minute)) {
		t.Errorf("ngày 01/10 giờ VN: total = %d, logs = %+v, err = %v; muốn 00:30 và 23:30", total, logs, err)
	}
}
