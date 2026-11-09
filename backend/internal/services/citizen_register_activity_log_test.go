package services_test

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// Tự đăng ký là mutation của công dân nên phải ghi citizen.register: actor là chính công dân, mô tả che CCCD.
func TestRegister_WritesActivityLog(t *testing.T) {
	f := newFixture(t)
	c, err := f.svc.Register(requestCtx(), validRegister())
	if err != nil {
		t.Fatal(err)
	}
	logs := activityLogs(t, f.db)
	if len(logs) != 1 {
		t.Fatalf("có %d dòng log, muốn 1: %+v", len(logs), logs)
	}
	wantLog(t, logs[0], models.ActionCitizenRegister, models.EntityCitizen, c.ID, c.ID)
	if logs[0].ActorType == nil || *logs[0].ActorType != models.ActorCitizen || logs[0].ActorName == nil || *logs[0].ActorName != c.FullName {
		t.Errorf("actor = %v %v", logs[0].ActorType, logs[0].ActorName)
	}
	desc := logs[0].Description
	// CCCD chỉ còn 4 số cuối, không có mật khẩu, email, SĐT (kể cả dạng đã chuẩn hóa).
	if !strings.Contains(desc, "********0123") {
		t.Errorf("mô tả %q phải có CCCD đã che ********0123", desc)
	}
	for _, secret := range []string{c.CitizenIDNumber, "mat-khau", c.Email, "an.nguyen", c.Phone, "0912"} {
		if strings.Contains(desc, secret) {
			t.Errorf("mô tả %q lộ %q", desc, secret)
		}
	}
}

// Đăng ký bị từ chối (sai dữ liệu 422, trùng liên hệ 409) không ghi gì: chưa có mutation nào.
func TestRegister_RejectedWritesNoActivityLog(t *testing.T) {
	f := newFixture(t)
	if _, err := f.svc.Register(requestCtx(), validRegister()); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		mutate func(r *dto.RegisterCitizenRequest)
		status int
	}{
		{"CCCD sai độ dài", func(r *dto.RegisterCitizenRequest) { r.CitizenIDNumber = "123" }, 422},
		{"họ tên rỗng", func(r *dto.RegisterCitizenRequest) { r.FullName = "  " }, 422},
		{"mật khẩu ngắn", func(r *dto.RegisterCitizenRequest) { r.Password = "ngan" }, 422},
		{"email sai", func(r *dto.RegisterCitizenRequest) { r.Email = "khong-phai-email" }, 422},
		{"SĐT sai", func(r *dto.RegisterCitizenRequest) { r.Phone = "abc" }, 422},
		{"trùng toàn bộ", func(r *dto.RegisterCitizenRequest) {}, 409},
		{"chỉ trùng CCCD", func(r *dto.RegisterCitizenRequest) { r.Email, r.Phone = "khac@example.com", "0987654321" }, 409},
		{"chỉ trùng email", func(r *dto.RegisterCitizenRequest) { r.CitizenIDNumber, r.Phone = "001090000999", "0987654321" }, 409},
		{"chỉ trùng SĐT", func(r *dto.RegisterCitizenRequest) { r.CitizenIDNumber, r.Email = "001090000999", "khac@example.com" }, 409},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := validRegister()
			tc.mutate(&req)
			_, err := f.svc.Register(requestCtx(), req)
			wantAppErr(t, err, tc.status)
			if n := len(activityLogs(t, f.db)); n != 1 {
				t.Errorf("có %d dòng log, muốn 1 (chỉ lần đăng ký thành công đầu tiên)", n)
			}
		})
	}
}

// Nhánh đua: bản ghi trùng chen vào giữa bước kiểm và bước tạo (callback gorm chèn trước lệnh INSERT của Register),
// unique index chặn, Register báo 409 và không ghi log (không có tài khoản nào do lần gọi này tạo).
func TestRegister_DuplicateDetectedAtCreateWritesNoActivityLog(t *testing.T) {
	f := newFixture(t)
	req := validRegister()
	normalized := strings.TrimSpace(req.CitizenIDNumber)
	var injected atomic.Bool
	const hook = "test:inject-duplicate-citizen"
	err := f.db.Callback().Create().Before("gorm:create").Register(hook, func(tx *gorm.DB) {
		if tx.Statement.Table != "citizens" || !injected.CompareAndSwap(false, true) {
			return
		}
		// Chèn bằng f.db gốc (không dùng tx của callback): tx này nằm trong transaction của INSERT đang chạy, chèn chung sẽ bị rollback theo.
		other := &models.Citizen{
			CitizenIDNumber: normalized, PasswordHash: "x", FullName: "Người đăng ký trước", DateOfBirth: time.Date(1990, 5, 20, 0, 0, 0, 0, time.UTC),
			Gender: models.GenderMale, PermanentAddress: "Hà Nội", Phone: "0900000001", Email: "truoc@example.com", Status: models.AccountActive,
		}
		if err := f.db.Create(other).Error; err != nil {
			_ = tx.AddError(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.db.Callback().Create().Remove(hook) })

	_, err = f.svc.Register(requestCtx(), req)
	appErr := wantAppErr(t, err, 409)
	if appErr.Fields["citizen_id_number"] == "" {
		t.Errorf("409 phải nêu ô CCCD: %+v", appErr)
	}
	if !injected.Load() {
		t.Fatal("callback chưa chạy: test không ép được nhánh đua")
	}
	if n := len(activityLogs(t, f.db)); n != 0 {
		t.Errorf("có %d dòng log, muốn 0", n)
	}
}

// clearActivityLogs xóa log đã ghi (vd. dòng citizen.register của bước dựng dữ liệu) để test chỉ đếm thao tác đang kiểm.
func clearActivityLogs(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := db.Where("1 = 1").Delete(&models.ActivityLog{}).Error; err != nil {
		t.Fatal(err)
	}
}
