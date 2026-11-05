package services_test

import (
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// Một request khác ghi trùng khóa unique commit giữa lúc import đã kiểm xong và lúc ghi: unique index chặn, import
// phải trả 409 (ErrDuplicate → msgImportChanged) và dòng hợp lệ đứng trước cũng không được ghi.
func TestImport_DuplicateKeyRaceIsConflictForEveryEntity(t *testing.T) {
	cases := []struct {
		name, entity, content string
		model                 any
		blocker               func(t *testing.T, tx *gorm.DB, f importFixture)
	}{
		{
			name: "công dân", entity: dto.EntityCitizens, model: &models.Citizen{},
			content: citizenHeader +
				"001090000998,Công dân mới,1990-05-20,male,0912000002,moi@example.com,Hà Nội,\n" +
				"001090000999,Công dân trùng,1990-05-20,male,0912000003,trung@example.com,Hà Nội,\n",
			blocker: func(t *testing.T, tx *gorm.DB, _ importFixture) {
				c := models.Citizen{CitizenIDNumber: "001090000999", PasswordHash: "x", FullName: "Tạo tay", Gender: models.GenderMale,
					DateOfBirth: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), PermanentAddress: "Hà Nội", Phone: "0912000001",
					Email: "tao-tay@example.com", Status: models.AccountActive}
				if err := tx.Create(&c).Error; err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "phòng ban", entity: dto.EntityDepartments, model: &models.Department{},
			content: deptHeader + "MOI,Phòng mới,\ndup,Phòng trùng,\n",
			blocker: func(t *testing.T, tx *gorm.DB, _ importFixture) {
				if err := tx.Create(&models.Department{Code: "DUP", Name: "Tạo tay"}).Error; err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "dịch vụ", entity: dto.EntityServiceTypes, model: &models.ServiceType{},
			content: serviceHeader + "MOI,Dịch vụ mới,HT,TP,5,0,,\nDup,Dịch vụ trùng,HT,TP,5,0,,\n",
			blocker: func(t *testing.T, tx *gorm.DB, f importFixture) {
				var dept models.Department
				var cat models.ServiceCategory
				if err := f.db.Where("code = ?", "TP").Take(&dept).Error; err != nil {
					t.Fatal(err)
				}
				if err := f.db.Where("code = ?", "HT").Take(&cat).Error; err != nil {
					t.Fatal(err)
				}
				s := models.ServiceType{Code: "DUP", Name: "Tạo tay", CategoryID: cat.ID, DepartmentID: dept.ID, ProcessingTimeDays: 3}
				if err := tx.Create(&s).Error; err != nil {
					t.Fatal(err)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newImportFixture(t)
			newServiceRefs(t, f) // tc.entity khác dịch vụ cũng được thêm phòng TP + nhóm HT, vô hại
			tx := f.db.Begin()
			defer tx.Rollback()
			var pid int
			tx.Raw("SELECT pg_backend_pid()").Scan(&pid)
			tc.blocker(t, tx, f)
			before := countRows(t, f.db, tc.model)
			done := make(chan error, 1)
			go func() {
				_, err := f.run(tc.entity, tc.content)
				done <- err
			}()
			waitUntilBlockedBy(t, f.db, pid)
			if err := tx.Commit().Error; err != nil {
				t.Fatal(err)
			}
			wantConflict(t, <-done)
			if after := countRows(t, f.db, tc.model); after != before+1 {
				t.Errorf("có %d bản ghi; muốn %d (chỉ bản tạo tay, import không ghi dòng nào)", after, before+1)
			}
		})
	}
}
