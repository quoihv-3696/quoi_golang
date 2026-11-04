package services_test

import (
	"context"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestAdminApplicationService_Delete(t *testing.T) {
	svc, f := newAdminAppService(t)
	ctx := auth.WithActor(context.Background(), auth.Actor{Type: models.ActorStaff, ID: f.Super.ID, Name: f.Super.FullName})

	if err := svc.Delete(ctx, f.Super, f.A1.ID); !isStatus(err, 409) { // chưa trả kết quả
		t.Errorf("hồ sơ đang mở: %v, muốn 409", err)
	}
	if err := svc.Delete(ctx, f.MgrA, f.Returned.ID); !isStatus(err, 403) {
		t.Errorf("manager xóa: %v, muốn 403", err)
	}
	for _, id := range []uint{f.Deleted.ID, 999999} {
		if err := svc.Delete(ctx, f.Super, id); !isStatus(err, 404) {
			t.Errorf("hồ sơ %d: %v, muốn 404", id, err)
		}
	}
	if logs := activityLogs(t, f.DB); len(logs) != 0 {
		t.Fatalf("lỗi mà vẫn ghi log: %+v", logs)
	}

	doc := &models.ApplicationDocument{ApplicationID: f.Returned.ID, Kind: models.DocumentSubmission, FileName: "kq.pdf", StoragePath: "x",
		MimeType: "application/pdf", SizeBytes: 1}
	if err := f.DB.Create(doc).Error; err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, f.Super, f.Returned.ID); err != nil {
		t.Fatal(err)
	}
	var app models.Application
	if err := f.DB.Unscoped().First(&app, f.Returned.ID).Error; err != nil || !app.DeletedAt.Valid {
		t.Fatalf("chưa xóa mềm: %+v, err %v", app, err)
	}
	var docs, hist int64
	if err := f.DB.Model(&models.ApplicationDocument{}).Where("application_id = ?", f.Returned.ID).Count(&docs).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.DB.Model(&models.ApplicationHistory{}).Where("application_id = ?", f.Returned.ID).Count(&hist).Error; err != nil {
		t.Fatal(err)
	}
	if docs != 1 || hist != 2 {
		t.Errorf("tài liệu %d, lịch sử %d; muốn giữ 1 và 2", docs, hist)
	}
	logs := activityLogs(t, f.DB)
	if len(logs) != 1 || logs[0].Action != models.ActionApplicationDelete || *logs[0].EntityID != f.Returned.ID ||
		!strings.Contains(logs[0].Description, f.Returned.Code) || *logs[0].ActorID != f.Super.ID {
		t.Errorf("activity log = %+v", logs)
	}
	if err := svc.Delete(ctx, f.Super, f.Returned.ID); !isStatus(err, 404) { // xóa lần hai
		t.Errorf("xóa lại: %v, muốn 404", err)
	}
}

func TestMyApplicationSupplement_ResetsAssigneeSeen(t *testing.T) {
	f := newMyAppFixture(t)
	f.requireSupplement(t)
	testutil.RequireOK(t, f.db.Model(&f.app).Update("assignee_seen_at", f.app.SubmittedAt))
	if _, err := f.my.Supplement(asCitizen(f.citizen), f.citizen, f.app.Code, "bổ sung", supplementParts()); err != nil {
		t.Fatal(err)
	}
	var app models.Application
	if err := f.db.First(&app, f.app.ID).Error; err != nil {
		t.Fatal(err)
	}
	if app.AssigneeSeenAt != nil {
		t.Errorf("nộp bổ sung phải đặt lại seen_at, còn %v", app.AssigneeSeenAt)
	}
}
