package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestApplicationRepository_RecentByCitizen(t *testing.T) {
	db := testutil.DB(t)
	apps := repository.NewApplicationRepository(db)
	dept := testutil.Department(t, db, "TP")
	service := testutil.ServiceType(t, db, "KS", dept.ID)
	removedService := testutil.ServiceType(t, db, "CU", dept.ID)
	citizen := seedCitizen(t, db, "001090000123", "Nguyễn Văn An", "an@example.com", "0911000001")

	// 7 hồ sơ của công dân, nộp cách nhau 1 giờ: hồ sơ i nộp lúc base + i giờ (i lớn hơn = mới hơn).
	base := time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC)
	mine := make([]*models.Application, 7)
	for i := range mine {
		svc := service
		if i == 5 {
			svc = removedService
		}
		a := testutil.Application(t, db, svc, nil, i == 4)
		db.Model(a).Updates(map[string]any{"citizen_id": citizen.ID, "submitted_at": base.Add(time.Duration(i) * time.Hour)})
		mine[i] = a
	}
	// Hồ sơ 3 và 2 cùng giờ nộp: hòa thì id lớn hơn đứng trước.
	db.Model(mine[3]).Update("submitted_at", base.Add(2*time.Hour))
	db.Model(mine[2]).Update("status", models.StatusProcessing)
	// Hồ sơ mới nhất đã xóa mềm không được tính; dịch vụ đã xóa mềm vẫn hiện tên.
	db.Delete(mine[6])
	db.Delete(removedService)
	// Hồ sơ của người khác, nộp sau tất cả.
	other := testutil.Application(t, db, service, nil, false)
	db.Model(other).Update("submitted_at", base.Add(24*time.Hour))

	rows, err := apps.RecentByCitizen(context.Background(), citizen.ID, 5)
	if err != nil {
		t.Fatal(err)
	}
	wantIDs := []uint{mine[5].ID, mine[4].ID, mine[3].ID, mine[2].ID, mine[1].ID}
	if len(rows) != len(wantIDs) {
		t.Fatalf("có %d hồ sơ; muốn %d", len(rows), len(wantIDs))
	}
	for i, id := range wantIDs {
		if rows[i].ID != id {
			t.Errorf("vị trí %d = hồ sơ %d; muốn %d", i, rows[i].ID, id)
		}
	}
	if r := rows[0]; r.ServiceName != removedService.Name || r.Code != mine[5].Code || r.Status != models.StatusReceived ||
		r.StatusName != "Đã tiếp nhận" || !r.SubmittedAt.Equal(base.Add(5*time.Hour)) || r.ReturnedAt != nil {
		t.Errorf("hồ sơ của dịch vụ đã xóa: %+v", r)
	}
	if r := rows[1]; r.ServiceName != service.Name || r.Status != models.StatusApproved || r.ReturnedAt == nil {
		t.Errorf("hồ sơ đã trả kết quả: %+v", r)
	}
	if r := rows[3]; r.Status != models.StatusProcessing || r.StatusName != "Đang xử lý" {
		t.Errorf("nhãn trạng thái: %+v", r)
	}

	if rows, err := apps.RecentByCitizen(context.Background(), citizen.ID+1000, 5); err != nil || len(rows) != 0 {
		t.Errorf("công dân không có hồ sơ: %v, %v; muốn rỗng", rows, err)
	}
}

// Nhiều hồ sơ cùng giờ nộp: hồ sơ id lớn hơn (nộp sau) đứng trước, kể cả khi bị cắt bởi limit. Không có thứ tự phụ
// theo id thì PostgreSQL trả hồ sơ cùng giờ theo vị trí lưu, giữ các hồ sơ cũ nhất.
func TestApplicationRepository_RecentByCitizenBreaksTiesByNewestID(t *testing.T) {
	db := testutil.DB(t)
	apps := repository.NewApplicationRepository(db)
	service := testutil.ServiceType(t, db, "KS", testutil.Department(t, db, "TP").ID)
	citizen := seedCitizen(t, db, "001090000123", "Nguyễn Văn An", "an@example.com", "0911000001")
	at := time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC)
	ids := make([]uint, 5)
	for i := range ids {
		a := testutil.Application(t, db, service, nil, false)
		db.Model(a).Updates(map[string]any{"citizen_id": citizen.ID, "submitted_at": at})
		ids[i] = a.ID
	}

	rows, err := apps.RecentByCitizen(context.Background(), citizen.ID, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0].ID != ids[4] || rows[1].ID != ids[3] || rows[2].ID != ids[2] {
		t.Errorf("hồ sơ cùng giờ = %v; muốn id %d, %d, %d", rows, ids[4], ids[3], ids[2])
	}
}
