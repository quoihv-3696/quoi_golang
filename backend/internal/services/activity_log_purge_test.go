package services_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// Mốc xóa là 00:00 giờ Việt Nam ngày before: 01:00 giờ VN ngày đó (= 18:00 UTC hôm trước) phải còn.
func TestActivityLog_PurgeDeletesOnlyRowsBeforeVietnamMidnight(t *testing.T) {
	db, svc := newActivityService(t)
	cutoff := vietnamDay(-services.ActivityLogRetentionDays)
	for _, at := range []time.Time{cutoff.Add(-time.Microsecond), cutoff.AddDate(0, -3, 0), cutoff, cutoff.Add(time.Hour), time.Now()} {
		db.Create(&models.ActivityLog{Action: models.ActionAuthLogin, Description: "d", CreatedAt: at})
	}
	ctx := auth.WithActor(auth.WithClientIP(context.Background(), "203.0.113.9"),
		auth.Actor{Type: models.ActorStaff, ID: 1, Name: "Quản trị hệ thống"})

	deleted, err := svc.Purge(ctx, " "+cutoff.Format(dto.DateLayout)+" ")
	if err != nil || deleted != 2 {
		t.Fatalf("Purge = %d, %v; muốn xóa 2 dòng", deleted, err)
	}
	logs := activityLogs(t, db)
	if len(logs) != 4 {
		t.Fatalf("còn %d dòng; muốn 3 dòng cũ + 1 dòng purge", len(logs))
	}
	audit := logs[3]
	wantDesc := "Xóa 2 dòng nhật ký trước ngày " + cutoff.Format("02/01/2006")
	if audit.Action != models.ActionActivityLogPurge || audit.Description != wantDesc || audit.ActorName == nil ||
		*audit.ActorName != "Quản trị hệ thống" || audit.IPAddress == nil || *audit.IPAddress != "203.0.113.9" {
		t.Errorf("dòng purge = %+v; muốn action purge, mô tả %q, actor và IP từ ctx", audit, wantDesc)
	}
}

// Chỉ xóa được log cũ hơn 30 ngày; ngày sai định dạng hoặc quá gần thì 422 và không xóa gì.
func TestActivityLog_PurgeRejectsRecentOrMalformedDates(t *testing.T) {
	db, svc := newActivityService(t)
	db.Create(&models.ActivityLog{Action: models.ActionAuthLogin, Description: "d", CreatedAt: time.Now().AddDate(-1, 0, 0)})
	tooRecent := vietnamDay(-services.ActivityLogRetentionDays + 1).Format(dto.DateLayout)
	for _, before := range []string{"", "2026-02-30", "01/10/2026", tooRecent, vietnamDay(0).Format(dto.DateLayout)} {
		_, err := svc.Purge(context.Background(), before)
		if appErr := wantAppErr(t, err, 422); appErr.Fields["before"] == "" {
			t.Errorf("before = %q: fields = %v; muốn lỗi ở before", before, appErr.Fields)
		}
	}
	appErr := wantAppErr(t, func() error { _, err := svc.Purge(context.Background(), tooRecent); return err }(), 422)
	if want := vietnamDay(-services.ActivityLogRetentionDays).Format("02/01/2006"); !strings.Contains(appErr.Fields["before"], want) {
		t.Errorf("thông báo %q phải nêu ngày muộn nhất được chọn %s", appErr.Fields["before"], want)
	}
	if n := len(activityLogs(t, db)); n != 1 {
		t.Errorf("còn %d dòng; muốn 1 (không xóa, không ghi dòng purge)", n)
	}
}
