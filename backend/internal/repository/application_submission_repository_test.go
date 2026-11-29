package repository_test

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestApplicationSubmission_NextCodeUsesVietnamDateAndSequence(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewApplicationSubmissionRepository(db)
	ctx := context.Background()
	// 18:00 UTC ngày 1/11 = 01:00 ngày 2/11 giờ Việt Nam.
	at := time.Date(2026, 11, 1, 18, 0, 0, 0, time.UTC)
	first, err := repo.NextCode(ctx, at)
	if err != nil {
		t.Fatal(err)
	}
	second, err := repo.NextCode(ctx, at)
	if err != nil {
		t.Fatal(err)
	}
	if first != "HS-20261102-000001" || second != "HS-20261102-000002" {
		t.Errorf("mã = %q, %q; muốn HS-20261102-000001, HS-20261102-000002", first, second)
	}
	if !regexp.MustCompile(`^HS-\d{8}-\d{6}$`).MatchString(first) {
		t.Errorf("mã %q sai định dạng", first)
	}
}

func TestApplicationSubmission_InsertsRecords(t *testing.T) {
	db := testutil.DB(t)
	ctx := context.Background()
	dept := testutil.Department(t, db, "TP")
	service := testutil.ServiceType(t, db, "KS", dept.ID)
	staff := testutil.Staff(t, db, "an@dvc.local", models.RoleStaff, &dept.ID)
	citizen := seedCitizen(t, db, "001090000123", "Nguyễn Văn An", "an@example.com", "0911000001")
	repo := repository.NewApplicationSubmissionRepository(db)
	at := time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)

	code, err := repo.NextCode(ctx, at)
	if err != nil {
		t.Fatal(err)
	}
	app := &models.Application{Code: code, CitizenID: citizen.ID, ServiceTypeID: service.ID, DepartmentID: dept.ID,
		AssigneeID: &staff.ID, Status: models.StatusReceived, FormData: models.MustJSON(map[string]any{"a": 1}),
		FormFields: models.MustJSON([]map[string]any{{"key": "a"}}), SubmittedAt: at}
	if err := repo.CreateApplication(ctx, app); err != nil {
		t.Fatal(err)
	}
	key := "ct01"
	docs := []models.ApplicationDocument{
		{ApplicationID: app.ID, Kind: models.DocumentSubmission, FieldKey: &key, FileName: "a.pdf", StoragePath: "x/1.pdf", MimeType: "application/pdf", SizeBytes: 10},
		{ApplicationID: app.ID, Kind: models.DocumentSubmission, FieldKey: &key, FileName: "b.png", StoragePath: "x/2.png", MimeType: "image/png", SizeBytes: 20},
	}
	if err := repo.AddDocuments(ctx, docs); err != nil {
		t.Fatal(err)
	}
	if err := repo.AddDocuments(ctx, nil); err != nil {
		t.Fatalf("AddDocuments không tệp: %v", err)
	}
	received := models.StatusReceived
	if err := repo.AddHistory(ctx, &models.ApplicationHistory{ApplicationID: app.ID, RecipientID: &staff.ID,
		Action: models.ActionSubmit, ToStatus: &received}); err != nil {
		t.Fatal(err)
	}
	n := &models.Notification{CitizenID: citizen.ID, ApplicationID: &app.ID, Type: models.NotificationReceived, Title: "t", Body: "b"}
	if err := repo.CreateNotification(ctx, n); err != nil {
		t.Fatal(err)
	}
	if err := repo.MarkEmailed(ctx, n.ID, at); err != nil {
		t.Fatal(err)
	}
	// Lần ghi sau không đè lần đầu (event notification.emailed là at-least-once).
	if err := repo.MarkEmailed(ctx, n.ID, at.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	var got models.Application
	db.First(&got, app.ID)
	if string(got.FormFields) != `[{"key": "a"}]` || got.Status != models.StatusReceived || got.AssigneeID == nil || *got.AssigneeID != staff.ID {
		t.Errorf("hồ sơ lưu = %+v", got)
	}
	var stored []models.ApplicationDocument
	db.Where("application_id = ?", app.ID).Order("id").Find(&stored)
	if len(stored) != 2 || stored[0].FieldKey == nil || *stored[0].FieldKey != "ct01" || stored[1].FileName != "b.png" {
		t.Errorf("tài liệu = %+v", stored)
	}
	var gotN models.Notification
	db.First(&gotN, n.ID)
	if gotN.EmailedAt == nil || !gotN.EmailedAt.Equal(at) {
		t.Errorf("emailed_at = %v, muốn %v", gotN.EmailedAt, at)
	}
	name, err := repo.StatusName(ctx, models.StatusReceived)
	if err != nil || name != "Đã tiếp nhận" {
		t.Errorf("StatusName = %q, %v", name, err)
	}
}
