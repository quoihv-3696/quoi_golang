package services_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

func TestImportCitizens_ValidFile(t *testing.T) {
	f := newImportFixture(t)
	content := citizenHeader +
		"001090000123,Nguyễn Văn An,1990-05-20,male,0912345678,an@example.com,Hà Nội,45 Nguyễn Trãi\n" +
		"001090000124,Trần Thị Bình,1985-01-02,FEMALE,+84 912 345 679,Binh@Example.com,Huế,\n"
	n, err := f.run(dto.EntityCitizens, content)
	if err != nil || n != 2 {
		t.Fatalf("Import = %d, %v; muốn 2, nil", n, err)
	}
	var got []models.Citizen
	f.db.Order("id").Find(&got)
	if len(got) != 2 || got[1].Email != "binh@example.com" || got[1].Gender != models.GenderFemale || got[1].Address != nil {
		t.Fatalf("citizens = %+v", got)
	}
	for _, c := range got {
		if !c.MustChangePassword || !c.EmailNotifications || c.Status != models.AccountActive {
			t.Errorf("tài khoản import phải bắt đổi mật khẩu, nhận email, hoạt động: %+v", c)
		}
		if !auth.CheckPassword(c.PasswordHash, importPassword) {
			t.Error("mật khẩu không phải mật khẩu mặc định")
		}
	}
	if got[0].PasswordHash != got[1].PasswordHash {
		t.Error("hash mật khẩu phải tính đúng một lần cho cả file (mọi dòng cùng hash)")
	}
	var log models.ActivityLog
	if err := f.db.Where("action = ?", models.ActionCitizenImport).Take(&log).Error; err != nil {
		t.Fatalf("thiếu activity log: %v", err)
	}
	if log.Description != "Nhập CSV 2 công dân" || strings.Contains(log.Description, "001090000123") {
		t.Errorf("description = %q", log.Description)
	}
}

func TestImportCitizens_ValidatorErrorsOnRightColumns(t *testing.T) {
	f := newImportFixture(t)
	content := citizenHeader +
		"001090000123,Nguyễn Văn An,1990-05-20,male,0912345678,an@example.com,Hà Nội,\n" +
		"123,,2999-01-01,x,abc,khong-phai-email,,\n" +
		"001090000125,Lê C,1990-05-20,male,0912345680,c@example.com,Hà Nội,\n"
	_, err := f.run(dto.EntityCitizens, content)
	rows := wantImportRows(t, err, 7)
	for _, col := range []string{"citizen_id_number", "full_name", "date_of_birth", "gender", "phone", "email", "permanent_address"} {
		wantRowError(t, rows, 3, col, "")
	}
	if countRows(t, f.db, &models.Citizen{}) != 0 {
		t.Error("có dòng lỗi thì không được ghi dòng nào (kể cả các dòng hợp lệ)")
	}
}

func TestImportCitizens_DuplicatesInFile(t *testing.T) {
	f := newImportFixture(t)
	content := citizenHeader +
		"001090000123,A,1990-05-20,male,0912345678,an@example.com,Hà Nội,\n" +
		"001090000123,B,1990-05-20,male,0912345679,b@example.com,Hà Nội,\n" +
		"001090000125,C,1990-05-20,male,0912 345 678,AN@example.com,Hà Nội,\n"
	_, err := f.run(dto.EntityCitizens, content)
	rows := wantImportRows(t, err, 3)
	wantRowError(t, rows, 3, "citizen_id_number", "dòng 2")
	wantRowError(t, rows, 4, "email", "dòng 2")
	wantRowError(t, rows, 4, "phone", "dòng 2")
}

func TestImportCitizens_DuplicatesInDBCaseInsensitiveAndIgnoresDeleted(t *testing.T) {
	f := newImportFixture(t)
	existing := models.Citizen{CitizenIDNumber: "001090000123", PasswordHash: "x", FullName: "Cũ", Gender: models.GenderMale,
		PermanentAddress: "HN", Phone: "0912345678", Email: "An@Example.com", Status: models.AccountActive}
	if err := f.db.Create(&existing).Error; err != nil {
		t.Fatal(err)
	}
	deleted := models.Citizen{CitizenIDNumber: "001090000200", PasswordHash: "x", FullName: "Đã xóa", Gender: models.GenderMale,
		PermanentAddress: "HN", Phone: "0912345700", Email: "gone@example.com", Status: models.AccountActive}
	if err := f.db.Create(&deleted).Error; err != nil {
		t.Fatal(err)
	}
	f.db.Delete(&deleted)
	content := citizenHeader +
		"001090000123,A,1990-05-20,male,0912345679,an@example.com,Hà Nội,\n" +
		"001090000124,B,1990-05-20,male,0912345678,b@example.com,Hà Nội,\n" +
		"001090000200,C,1990-05-20,male,0912345700,gone@example.com,Hà Nội,\n"
	_, err := f.run(dto.EntityCitizens, content)
	rows := wantImportRows(t, err, 3)
	wantRowError(t, rows, 2, "citizen_id_number", "CCCD đã được đăng ký")
	wantRowError(t, rows, 2, "email", "Email đã được dùng")
	wantRowError(t, rows, 3, "phone", "Số điện thoại đã được dùng")
	for _, r := range rows {
		if r.Row == 4 {
			t.Errorf("bản ghi đã xóa không được chặn import: %+v", r)
		}
	}
}

func TestImportCitizens_ManyErrorsAreCappedAt100(t *testing.T) {
	f := newImportFixture(t)
	var b strings.Builder
	b.WriteString(citizenHeader)
	for i := range 150 {
		fmt.Fprintf(&b, "%012d,A,1990-05-20,male,09%08d,u%d@example.com,Hà Nội,\n", i, i, i)
	}
	// Mọi dòng sai đúng một ô: giới tính.
	content := strings.ReplaceAll(b.String(), ",male,", ",khac-la,")
	_, err := f.run(dto.EntityCitizens, content)
	rows := wantImportRows(t, err, 150)
	if len(rows) != dto.MaxImportErrors {
		t.Fatalf("len(rows) = %d; muốn %d", len(rows), dto.MaxImportErrors)
	}
	if rows[0].Row != 2 || rows[99].Row != 101 {
		t.Errorf("các lỗi đầu theo số dòng: %d .. %d; muốn 2 .. 101", rows[0].Row, rows[99].Row)
	}
	if appErr := wantAppErr(t, err, 422); !strings.Contains(appErr.Message, "hiện 100 lỗi đầu") {
		t.Errorf("message = %q", appErr.Message)
	}
}
