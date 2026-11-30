package services_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/events"
)

func TestApplicationSubmit_ConcurrentSubmitsGetDistinctCodes(t *testing.T) {
	f := newSubmitFixture(t, oneMiB)
	const n = 10
	var wg sync.WaitGroup
	codes := make(chan string, n)
	errs := make(chan error, n)
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := f.submit(validFormData, validParts())
			if err != nil {
				errs <- err
				return
			}
			codes <- res.Code
		}()
	}
	wg.Wait()
	close(codes)
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for code := range codes {
		seen[code] = true
	}
	if len(seen) != n {
		t.Errorf("có %d mã khác nhau trong %d lần nộp: %v", len(seen), n, seen)
	}
	if got := f.count(t, &models.Application{}); got != n {
		t.Errorf("có %d hồ sơ, muốn %d", got, n)
	}
	if got := f.count(t, &models.Notification{}); got != n {
		t.Errorf("có %d thông báo, muốn %d", got, n)
	}
	if got := f.count(t, &models.OutboxEvent{}); got != n {
		t.Errorf("có %d event outbox, muốn %d", got, n)
	}
	if got := len(f.storedFiles(t)); got != 3*n {
		t.Errorf("có %d tệp, muốn %d", got, 3*n)
	}
}

// Công dân bị xóa mềm đúng lúc đang nộp (transaction xóa giữ khóa dòng công dân): lần nộp chờ rồi thấy tài khoản đã mất,
// không tạo hồ sơ mồ côi và xóa các tệp đã lưu.
func TestApplicationSubmit_CitizenSoftDeletedWhileSubmittingLeavesNoOrphan(t *testing.T) {
	f := newSubmitFixture(t, oneMiB)
	tx, done := f.holdAndWait(t, func(tx *gorm.DB) error {
		return tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&models.Citizen{}, f.citizen.ID).Error
	})
	if err := tx.Delete(&models.Citizen{}, f.citizen.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit().Error; err != nil {
		t.Fatal(err)
	}
	wantAppErr(t, <-done, 401)
	f.wantNothingCreated(t)
}

// Công dân bị khóa trong lúc nộp: 403 account_locked, không tạo gì.
func TestApplicationSubmit_CitizenLockedWhileSubmitting(t *testing.T) {
	f := newSubmitFixture(t, oneMiB)
	tx, done := f.holdAndWait(t, func(tx *gorm.DB) error {
		return tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&models.Citizen{}, f.citizen.ID).Error
	})
	if err := tx.Model(&models.Citizen{}).Where("id = ?", f.citizen.ID).Update("status", models.AccountLocked).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit().Error; err != nil {
		t.Fatal(err)
	}
	if appErr := wantAppErr(t, <-done, 403); appErr.Code != apperr.CodeAccountLocked {
		t.Errorf("code = %q, muốn %q", appErr.Code, apperr.CodeAccountLocked)
	}
	f.wantNothingCreated(t)
}

// Phòng ban bị xóa mềm giữa lúc đọc và lúc ghi: dịch vụ coi như không còn nhận hồ sơ.
func TestApplicationSubmit_DepartmentDeletedWhileSubmitting(t *testing.T) {
	f := newSubmitFixture(t, oneMiB)
	tx, done := f.holdAndWait(t, func(tx *gorm.DB) error {
		return tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&models.Department{}, f.dept.ID).Error
	})
	if err := tx.Delete(&models.Department{}, f.dept.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit().Error; err != nil {
		t.Fatal(err)
	}
	wantAppErr(t, <-done, 404)
	f.wantNothingCreated(t)
}

func TestApplicationSubmit_ServiceNotAccepting(t *testing.T) {
	f := newSubmitFixture(t, oneMiB)
	f.db.Model(f.service).Update("is_active", false)
	appErr := wantAppErr(t, submitErr(f), 404)
	if appErr.Message != "Dịch vụ không có hoặc không nhận hồ sơ" {
		t.Errorf("message = %q", appErr.Message)
	}
	f.wantNothingCreated(t)

	f.service.ID = 999999
	wantAppErr(t, submitErr(f), 404)
	f.wantNothingCreated(t)
}

func submitErr(f *submitFixture) error {
	_, err := f.submit(validFormData, validParts())
	return err
}

func TestApplicationSubmit_LockedCitizenGets403(t *testing.T) {
	f := newSubmitFixture(t, oneMiB)
	f.db.Model(f.citizen).Update("status", models.AccountLocked)
	if appErr := wantAppErr(t, submitErr(f), 403); appErr.Code != apperr.CodeAccountLocked {
		t.Errorf("code = %q", appErr.Code)
	}
	f.wantNothingCreated(t)
}

// Email thông báo đi theo cài đặt của công dân: khối email của event quyết định gửi hay không; emailed_at chỉ ghi khi
// notification-service gửi xong và báo lại.
func TestApplicationSubmit_EmailFollowsCitizenSetting(t *testing.T) {
	t.Run("tắt nhận email thì không gửi", func(t *testing.T) {
		f := newSubmitFixture(t, oneMiB)
		f.db.Model(f.citizen).Update("email_notifications", false)
		f.citizen.EmailNotifications = false
		if _, err := f.submit(validFormData, validParts()); err != nil {
			t.Fatal(err)
		}
		var n models.Notification
		f.db.First(&n)
		rows := outboxRows(t, f.db, events.TypeNotificationCreated)
		if e := notificationPayload(t, rows[0]).Email; e == nil || e.Deliver || n.EmailedAt != nil {
			t.Errorf("khối email = %+v, emailed_at = %v; muốn không gửi", e, n.EmailedAt)
		}
	})
	t.Run("emailed_at ghi khi notification.emailed tới", func(t *testing.T) {
		f := newSubmitFixture(t, oneMiB)
		if _, err := f.submit(validFormData, validParts()); err != nil {
			t.Fatal(err)
		}
		var n models.Notification
		f.db.First(&n)
		if n.EmailedAt != nil {
			t.Fatalf("emailed_at = %v trước khi notification-service gửi", n.EmailedAt)
		}
		svc := services.NewNotificationEmailedService(repository.NewApplicationStore(f.db),
			services.NewActivityLogService(repository.NewActivityLogRepository(f.db)))
		if err := svc.Apply(context.Background(), n.ID, time.Now()); err != nil {
			t.Fatal(err)
		}
		f.db.First(&n)
		if n.EmailedAt == nil || time.Since(*n.EmailedAt) > time.Minute {
			t.Errorf("emailed_at = %v", n.EmailedAt)
		}
	})
}
