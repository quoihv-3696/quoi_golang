package repository_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// ownFixture: công dân an với 5 hồ sơ nộp cách nhau 1 giờ (hồ sơ i nộp lúc base + i giờ), một hồ sơ của công dân khác.
type ownFixture struct {
	db      *gorm.DB
	repo    *repository.ApplicationRepository
	service *models.ServiceType
	citizen *models.Citizen
	mine    []*models.Application
	other   *models.Application
}

func newOwnFixture(t *testing.T) ownFixture {
	t.Helper()
	db := testutil.DB(t)
	dept := testutil.Department(t, db, "TP")
	service := testutil.ServiceType(t, db, "KS", dept.ID)
	citizen := seedCitizen(t, db, "001090000123", "Nguyễn Văn An", "an@example.com", "0911000001")
	base := time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC)
	f := ownFixture{db: db, repo: repository.NewApplicationRepository(db), service: service, citizen: citizen}
	for i := range 5 {
		a := testutil.Application(t, db, service, nil, false)
		db.Model(a).Updates(map[string]any{"citizen_id": citizen.ID, "submitted_at": base.Add(time.Duration(i) * time.Hour)})
		f.mine = append(f.mine, a)
	}
	f.other = testutil.Application(t, db, service, nil, false)
	db.Model(f.other).Update("submitted_at", base.Add(24*time.Hour))
	return f
}

func rowIDs(rows []repository.ApplicationRow) []uint {
	ids := make([]uint, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	return ids
}

func TestApplicationRepository_ListByCitizen_OrderPagingAndOwnOnly(t *testing.T) {
	f := newOwnFixture(t)
	ctx := context.Background()
	// Hồ sơ 3 và 2 cùng giờ nộp: hòa thì id lớn hơn đứng trước. Hồ sơ 4 đã xóa mềm.
	f.db.Model(f.mine[3]).Update("submitted_at", f.mine[2].SubmittedAt)
	f.db.Model(f.mine[2]).Update("submitted_at", f.mine[2].SubmittedAt)
	f.db.Delete(f.mine[4])

	rows, total, err := f.repo.ListByCitizen(ctx, f.citizen.ID, "", pagination.Page{Page: 1, Size: 3})
	if err != nil {
		t.Fatal(err)
	}
	if want := []uint{f.mine[3].ID, f.mine[2].ID, f.mine[1].ID}; total != 4 || !slices.Equal(rowIDs(rows), want) {
		t.Errorf("trang 1 = %v (total %d); muốn %v (total 4)", rowIDs(rows), total, want)
	}
	rows, total, err = f.repo.ListByCitizen(ctx, f.citizen.ID, "", pagination.Page{Page: 2, Size: 3})
	if err != nil {
		t.Fatal(err)
	}
	if want := []uint{f.mine[0].ID}; total != 4 || !slices.Equal(rowIDs(rows), want) {
		t.Errorf("trang 2 = %v (total %d); muốn %v", rowIDs(rows), total, want)
	}
	rows, _, _ = f.repo.ListByCitizen(ctx, f.citizen.ID, "", pagination.Page{Page: 9, Size: 3})
	if len(rows) != 0 {
		t.Errorf("trang quá cuối có %d dòng", len(rows))
	}
	if rows, total, _ = f.repo.ListByCitizen(ctx, 999999, "", pagination.Page{Page: 1, Size: 20}); len(rows) != 0 || total != 0 {
		t.Errorf("công dân lạ thấy %d hồ sơ", total)
	}
}

func TestApplicationRepository_ListByCitizen_StatusFilter(t *testing.T) {
	f := newOwnFixture(t)
	f.db.Model(f.mine[1]).Update("status", models.StatusProcessing)
	f.db.Model(f.mine[3]).Update("status", models.StatusProcessing)
	rows, total, err := f.repo.ListByCitizen(context.Background(), f.citizen.ID, models.StatusProcessing, pagination.Page{Page: 1, Size: 1})
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || !slices.Equal(rowIDs(rows), []uint{f.mine[3].ID}) || rows[0].StatusName != "Đang xử lý" {
		t.Errorf("lọc processing = %+v (total %d)", rows, total)
	}
	if _, total, _ = f.repo.ListByCitizen(context.Background(), f.citizen.ID, models.StatusRejected, pagination.Page{Page: 1, Size: 20}); total != 0 {
		t.Errorf("lọc rejected total = %d; muốn 0", total)
	}
}
