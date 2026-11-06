package repository_test

import (
	"context"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestStorageSweepRepository(t *testing.T) {
	db := testutil.DB(t)
	dept := testutil.Department(t, db, "TP")
	svc := testutil.ServiceType(t, db, "KS", dept.ID)
	app := testutil.Application(t, db, svc, nil, false)
	var ids []uint
	for _, p := range []string{"2026/01/a.pdf", "2026/01/b.pdf", "2026/01/c.pdf"} {
		d := models.ApplicationDocument{ApplicationID: app.ID, Kind: models.DocumentSubmission, FileName: "f.pdf", StoragePath: p, MimeType: "application/pdf", SizeBytes: 1}
		if err := db.Create(&d).Error; err != nil {
			t.Fatal(err)
		}
		ids = append(ids, d.ID)
	}
	repo := repository.NewStorageSweepRepository(db)
	ctx := context.Background()

	refs, err := repo.ReferencedPaths(ctx, []string{"2026/01/a.pdf", "2026/01/zzz.pdf"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := refs["2026/01/a.pdf"]; !ok || len(refs) != 1 {
		t.Fatalf("refs = %v", refs)
	}
	if refs, err = repo.ReferencedPaths(ctx, nil); err != nil || len(refs) != 0 {
		t.Fatalf("danh sách rỗng: %v %v", refs, err)
	}

	page, err := repo.DocumentsBefore(ctx, 0, 2)
	if err != nil || len(page) != 2 || page[0].ID != ids[2] || page[1].ID != ids[1] {
		t.Fatalf("trang 1 = %+v %v", page, err)
	}
	page, err = repo.DocumentsBefore(ctx, page[1].ID, 2)
	if err != nil || len(page) != 1 || page[0].ID != ids[0] || page[0].StoragePath != "2026/01/a.pdf" {
		t.Fatalf("trang 2 = %+v %v", page, err)
	}
}
