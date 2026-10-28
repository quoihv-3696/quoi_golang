package database_test

import (
	"bytes"
	"errors"
	"log"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/awesome-academy/quoi_golang/backend/internal/database"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Đăng ký trùng CCCD làm INSERT lỗi: log phải có câu lệnh để điều tra nhưng không được có dữ liệu cá nhân.
func TestNewLogger_FailedQueryLogsNoPersonalData(t *testing.T) {
	var buf bytes.Buffer
	db := testutil.DB(t).Session(&gorm.Session{Logger: database.NewLogger(log.New(&buf, "", 0), logger.Warn)})

	const cccd, hash, name = "001093095712", "$2a$10$secret.hash.value", "Nguyễn Văn Log"
	newCitizen := func() *models.Citizen {
		return &models.Citizen{CitizenIDNumber: cccd, PasswordHash: hash, FullName: name,
			DateOfBirth: time.Date(1993, 1, 1, 0, 0, 0, 0, time.UTC), Gender: models.GenderMale,
			PermanentAddress: "Hà Nội", Phone: "0912345678", Email: "log@test.local", Status: models.AccountActive}
	}
	createOrFail(t, db, newCitizen())
	if err := db.Create(newCitizen()).Error; !errors.Is(err, gorm.ErrDuplicatedKey) {
		t.Fatalf("tạo trùng CCCD: muốn ErrDuplicatedKey, được %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, `INSERT INTO "citizens"`) || !strings.Contains(out, "$1") {
		t.Fatalf("log phải có câu INSERT với placeholder, được:\n%s", out)
	}
	for _, secret := range []string{cccd, hash, name} {
		if strings.Contains(out, secret) {
			t.Errorf("log lộ %q:\n%s", secret, out)
		}
	}
}

func TestNewLogger_RecordNotFoundIsNotLogged(t *testing.T) {
	var buf bytes.Buffer
	db := testutil.DB(t).Session(&gorm.Session{Logger: database.NewLogger(log.New(&buf, "", 0), logger.Warn)})

	err := db.Where("citizen_id_number = ?", "999999999999").First(&models.Citizen{}).Error
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("muốn ErrRecordNotFound, được %v", err)
	}
	if buf.Len() != 0 {
		t.Errorf("không tìm thấy bản ghi không phải lỗi, log phải trống, được:\n%s", buf.String())
	}
}
