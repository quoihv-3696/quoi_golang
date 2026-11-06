package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

func TestApplicationRepository_FindOwn_OtherCitizenAndMissingAreNotFound(t *testing.T) {
	f := newOwnFixture(t)
	ctx := context.Background()
	app := f.mine[0]
	if got, err := f.repo.FindOwnByCode(ctx, f.citizen.ID, app.Code); err != nil || got.ID != app.ID {
		t.Fatalf("FindOwnByCode của chủ = %v, %v", got, err)
	}
	for name, err := range map[string]error{
		"người khác":  second(f.repo.FindOwnByCode(ctx, f.other.CitizenID, app.Code)),
		"mã sai":      second(f.repo.FindOwnByCode(ctx, f.citizen.ID, "HS-NOPE")),
		"detail khác": second(f.repo.FindOwnDetail(ctx, f.other.CitizenID, app.Code)),
		"detail sai":  second(f.repo.FindOwnDetail(ctx, f.citizen.ID, "HS-NOPE")),
	} {
		if !errors.Is(err, repository.ErrNotFound) {
			t.Errorf("%s: err = %v; muốn ErrNotFound", name, err)
		}
	}
	f.db.Delete(app)
	if _, err := f.repo.FindOwnDetail(ctx, f.citizen.ID, app.Code); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("hồ sơ đã xóa mềm: err = %v", err)
	}
}

func second[T any](_ T, err error) error { return err }

func TestApplicationRepository_FindOwnDetail_ServiceDepartmentDocumentsHistories(t *testing.T) {
	f := newOwnFixture(t)
	ctx := context.Background()
	app := f.mine[0]
	addr := "12 Lê Lợi"
	f.db.Model(&models.Department{}).Where("id = ?", f.service.DepartmentID).Update("address", addr)
	t0 := time.Date(2026, 10, 2, 8, 0, 0, 0, time.UTC)
	// Chèn ngược thứ tự thời gian để thấy sắp xếp tăng dần theo created_at (hòa thì id).
	for i, at := range []time.Time{t0.Add(2 * time.Hour), t0, t0} {
		name := string(rune('a' + i))
		f.db.Create(&models.ApplicationDocument{ApplicationID: app.ID, Kind: models.DocumentSubmission, FileName: name,
			StoragePath: name, MimeType: "application/pdf", SizeBytes: 1, CreatedAt: at})
		f.db.Create(&models.ApplicationHistory{ApplicationID: app.ID, Action: models.ActionSubmit, CreatedAt: at, Note: &name})
	}
	f.db.Create(&models.ApplicationDocument{ApplicationID: f.other.ID, Kind: models.DocumentSubmission, FileName: "x", StoragePath: "x", MimeType: "image/png"})
	// Dịch vụ và phòng ban xóa mềm vẫn cho tên.
	f.db.Delete(f.service)
	f.db.Delete(&models.Department{}, f.service.DepartmentID)

	d, err := f.repo.FindOwnDetail(ctx, f.citizen.ID, app.Code)
	if err != nil {
		t.Fatal(err)
	}
	if d.ID != app.ID || d.StatusName != "Đã tiếp nhận" || d.ServiceName != f.service.Name || d.ServiceCode != f.service.Code ||
		d.DepartmentName != "Phòng TP" || d.DepartmentAddress == nil || *d.DepartmentAddress != addr {
		t.Errorf("detail = %+v", d)
	}
	var docs, notes []string
	for _, doc := range d.Documents {
		docs = append(docs, doc.FileName)
	}
	for _, h := range d.Histories {
		notes = append(notes, *h.Note)
	}
	if len(docs) != 3 || docs[0] != "b" || docs[1] != "c" || docs[2] != "a" || len(notes) != 3 || notes[0] != "b" || notes[2] != "a" {
		t.Errorf("tài liệu %v, lịch sử %v; muốn b c a", docs, notes)
	}
}

func TestApplicationRepository_FindOwnDocument(t *testing.T) {
	f := newOwnFixture(t)
	ctx := context.Background()
	doc := &models.ApplicationDocument{ApplicationID: f.mine[0].ID, Kind: models.DocumentSubmission, FileName: "a.pdf",
		StoragePath: "p/a.pdf", MimeType: "application/pdf", SizeBytes: 5}
	f.db.Create(doc)
	if got, err := f.repo.FindOwnDocument(ctx, f.citizen.ID, f.mine[0].Code, doc.ID); err != nil || got.StoragePath != "p/a.pdf" {
		t.Fatalf("của chủ = %v, %v", got, err)
	}
	// Hồ sơ đã xóa mềm: tài liệu của nó cũng không tải được.
	f.db.Delete(f.mine[0])
	if _, err := f.repo.FindOwnDocument(ctx, f.citizen.ID, f.mine[0].Code, doc.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("hồ sơ đã xóa mềm: err = %v; muốn ErrNotFound", err)
	}
	f.db.Unscoped().Model(f.mine[0]).Update("deleted_at", nil)
	cases := map[string]error{
		"công dân khác":     second(f.repo.FindOwnDocument(ctx, f.other.CitizenID, f.mine[0].Code, doc.ID)),
		"hồ sơ khác":        second(f.repo.FindOwnDocument(ctx, f.citizen.ID, f.mine[1].Code, doc.ID)),
		"tài liệu không có": second(f.repo.FindOwnDocument(ctx, f.citizen.ID, f.mine[0].Code, doc.ID+1000)),
	}
	for name, err := range cases {
		if !errors.Is(err, repository.ErrNotFound) {
			t.Errorf("%s: err = %v; muốn ErrNotFound", name, err)
		}
	}
}

// Nộp bổ sung đổi trạng thái và đặt lại "chưa xem" trong một câu UPDATE, chỉ khi hồ sơ còn ở supplement_required.
func TestApplicationRepository_UpdateStatusFields_OnlyFromExpectedStatus(t *testing.T) {
	f := newOwnFixture(t)
	ctx := context.Background()
	app := f.mine[0]
	unseen := map[string]any{"assignee_seen_at": nil}
	if ok, err := f.repo.UpdateStatusFields(ctx, app.ID, models.StatusSupplementRequired, models.StatusProcessing, unseen); err != nil || ok {
		t.Fatalf("hồ sơ received: ok = %v, err = %v; muốn false", ok, err)
	}
	f.db.Model(app).Updates(map[string]any{"status": models.StatusSupplementRequired, "assignee_seen_at": time.Now()})
	if ok, err := f.repo.UpdateStatusFields(ctx, app.ID, models.StatusSupplementRequired, models.StatusProcessing, unseen); err != nil || !ok {
		t.Fatalf("hồ sơ supplement_required: ok = %v, err = %v; muốn true", ok, err)
	}
	var got models.Application
	if err := f.db.First(&got, app.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != models.StatusProcessing || got.AssigneeSeenAt != nil {
		t.Errorf("status = %s, seen_at = %v; muốn processing, NULL", got.Status, got.AssigneeSeenAt)
	}
	if ok, _ := f.repo.UpdateStatusFields(ctx, app.ID, models.StatusSupplementRequired, models.StatusProcessing, unseen); ok {
		t.Error("lần đổi thứ hai vẫn ok")
	}
}

func TestApplicationRepository_LockForUpdate(t *testing.T) {
	f := newOwnFixture(t)
	if got, err := f.repo.LockForUpdate(context.Background(), f.mine[0].ID); err != nil || got.Code != f.mine[0].Code {
		t.Errorf("LockForUpdate = %v, %v", got, err)
	}
	if _, err := f.repo.LockForUpdate(context.Background(), 999999); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("hồ sơ không có: err = %v", err)
	}
}

func TestApplicationRepository_FindByIdempotencyKey_ScopedToCitizenIncludesSoftDeleted(t *testing.T) {
	f := newOwnFixture(t)
	ctx := context.Background()
	const key = "6f1c1c0e-5b7e-4f6e-9d55-0b1b2a3c4d5e"
	app := f.mine[0]
	if _, err := f.repo.FindByIdempotencyKey(ctx, f.citizen.ID, key); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("chưa có key: err = %v; muốn ErrNotFound", err)
	}
	if err := f.db.Model(app).Update("idempotency_key", key).Error; err != nil {
		t.Fatal(err)
	}
	if got, err := f.repo.FindByIdempotencyKey(ctx, f.citizen.ID, key); err != nil || got.ID != app.ID {
		t.Fatalf("của chủ = %v, %v", got, err)
	}
	if _, err := f.repo.FindByIdempotencyKey(ctx, f.other.CitizenID, key); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("công dân khác: err = %v; muốn ErrNotFound", err)
	}
	f.db.Delete(app)
	if got, err := f.repo.FindByIdempotencyKey(ctx, f.citizen.ID, key); err != nil || got.ID != app.ID {
		t.Errorf("hồ sơ xóa mềm vẫn chiếm key, phải tìm thấy: %v, %v", got, err)
	}
}
