package services_test

import (
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// Người khác lấy SĐT mới sau lúc kiểm trùng nhưng trước lúc lưu: lần kiểm không thấy (transaction kia chưa commit),
// UPDATE chờ unique index rồi bị chặn khi bên kia commit. Phải báo 409 đúng ô phone (không phải email) và không lưu.
func TestCitizenProfileUpdate_UniqueIndexRaceReportsTakenField(t *testing.T) {
	f, profiles, an, binh := newProfileFixture(t)
	const newPhone = "0933000111"

	tx := f.db.Begin()
	defer tx.Rollback()
	var pid int
	if err := tx.Raw("SELECT pg_backend_pid()").Scan(&pid).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Model(&models.Citizen{}).Where("id = ?", binh.ID).Update("phone", newPhone).Error; err != nil {
		t.Fatal(err)
	}
	req := profileUpdate(t, f, an.ID, func(r *dto.UpdateProfileRequest) { r.Phone = newPhone })
	done := make(chan error, 1)
	go func() {
		_, err := profiles.Update(asCitizen(an), an, req)
		done <- err
	}()
	waitUntilBlockedBy(t, f.db, pid)
	if err := tx.Commit().Error; err != nil {
		t.Fatal(err)
	}

	appErr := wantConflict(t, <-done)
	if len(appErr.Fields) != 1 || appErr.Fields["phone"] == "" {
		t.Errorf("fields = %v; muốn đúng ô phone", appErr.Fields)
	}
	if got := reloadCitizen(t, f.db, an.ID); got.Phone != "0912345678" {
		t.Errorf("409 vẫn lưu SĐT: %q", got.Phone)
	}
	if n := logCount(t, f.db, models.ActionCitizenUpdate, an.ID); n != 0 {
		t.Errorf("409 vẫn ghi citizen.update %d lần", n)
	}
}
