package services_test

import (
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestApplicationSubmit_ValidationFailureSavesNothing(t *testing.T) {
	cases := map[string]struct {
		formData string
		parts    []services.SubmitPart
		field    string
	}{
		"thiếu họ tên":        {`{"agree":true,"ct01":"file_1"}`, validParts()[:1], "full_name"},
		"checkbox không tích": {`{"full_name":"An","agree":false,"ct01":"file_1"}`, validParts()[:1], "agree"},
		"thiếu tệp bắt buộc":  {`{"full_name":"An","agree":true}`, nil, "ct01"},
		"ô tệp thừa":          {`{"full_name":"An","agree":true,"ct01":"file_1"}`, validParts()[:2], "file_2"},
		"key lạ":              {`{"full_name":"An","agree":true,"ct01":"file_1","zzz":1}`, validParts()[:1], "zzz"},
		"JSON hỏng":           {`{`, validParts()[:1], "form_data"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newSubmitFixture(t, oneMiB)
			_, err := f.submit(tc.formData, tc.parts)
			appErr := wantAppErr(t, err, 422)
			if appErr.Fields[tc.field] == "" {
				t.Errorf("fields = %v, muốn có lỗi ở %s", appErr.Fields, tc.field)
			}
			f.wantNothingCreated(t)
		})
	}
}

func TestApplicationSubmit_FileErrorsDeleteFilesAlreadySaved(t *testing.T) {
	t.Run("sai loại tệp báo ở trường dùng tệp", func(t *testing.T) {
		f := newSubmitFixture(t, oneMiB)
		parts := validParts()[:2]
		parts[1].Content = strings.NewReader("chỉ là chữ, không phải pdf / jpg / png")
		_, err := f.submit(`{"full_name":"An","agree":true,"ct01":"file_1","proof":["file_2"]}`, parts)
		appErr := wantAppErr(t, err, 422)
		if len(appErr.Fields) != 1 || !strings.Contains(appErr.Fields["proof"], "file_2") {
			t.Errorf("fields = %v, muốn đúng một lỗi ở proof nhắc ô file_2", appErr.Fields)
		}
		f.wantNothingCreated(t) // tệp file_1 đã lưu trước đó phải bị xóa
	})
	t.Run("tệp quá lớn là 413", func(t *testing.T) {
		f := newSubmitFixture(t, 250)
		_, err := f.submit(validFormData, validParts()) // file_3 dài 400 byte
		wantAppErr(t, err, 413)
		f.wantNothingCreated(t)
	})
}

// Dịch vụ đổi giữa lúc đọc form và lúc ghi (transaction khác đang giữ khóa dòng dịch vụ): lỗi sau khi đã lưu tệp thì
// mọi tệp phải bị xóa và không còn bản ghi nào.
func TestApplicationSubmit_ServiceChangedBeforeTransactionDeletesSavedFiles(t *testing.T) {
	type edit struct {
		name   string
		status int
		code   string
		apply  func(f *submitFixture) map[string]any
	}
	otherDept := func(f *submitFixture) uint { return testutil.Department(t, f.db, "KHAC").ID }
	edits := []edit{
		{"dịch vụ bị tắt", 404, apperr.CodeNotFound, func(*submitFixture) map[string]any { return map[string]any{"is_active": false} }},
		{"dịch vụ bị xóa mềm", 404, apperr.CodeNotFound, func(*submitFixture) map[string]any { return map[string]any{"deleted_at": time.Now()} }},
		{"dịch vụ bị sửa", 409, apperr.CodeStaleUpdate, func(*submitFixture) map[string]any {
			return map[string]any{"name": "Tên mới", "updated_at": time.Now().Add(time.Second)}
		}},
		{"dịch vụ chuyển phòng", 409, apperr.CodeConflict, func(f *submitFixture) map[string]any {
			return map[string]any{"department_id": otherDept(f), "updated_at": time.Now().Add(time.Second)}
		}},
	}
	for _, e := range edits {
		t.Run(e.name, func(t *testing.T) {
			f := newSubmitFixture(t, oneMiB)
			updates := e.apply(f)
			tx, done := f.holdAndWait(t, func(tx *gorm.DB) error {
				return tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&models.ServiceType{}, f.service.ID).Error
			})
			if err := tx.Model(&models.ServiceType{}).Unscoped().Where("id = ?", f.service.ID).Updates(updates).Error; err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit().Error; err != nil {
				t.Fatal(err)
			}
			appErr := wantAppErr(t, <-done, e.status)
			if appErr.Code != e.code {
				t.Errorf("code = %q, muốn %q (%s)", appErr.Code, e.code, appErr.Message)
			}
			f.wantNothingCreated(t)
		})
	}
}

// Transaction nộp hồ sơ có hạn: transaction khác giữ khóa dòng dịch vụ quá lâu thì lần nộp trả 503 chứ không giữ kết nối
// DB chờ mãi, và tệp đã lưu bị xóa.
func TestApplicationSubmit_LockWaitPastTimeoutIsUnavailableAndDeletesFiles(t *testing.T) {
	f := newSubmitFixture(t, oneMiB)
	services.SetSubmitTxTimeout(f.svc, 300*time.Millisecond)
	tx := f.db.Begin()
	t.Cleanup(func() { tx.Rollback() })
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&models.ServiceType{}, f.service.ID).Error; err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	_, err := f.submit(validFormData, validParts())
	appErr := wantAppErr(t, err, 503)
	if appErr.Code != apperr.CodeUnavailable {
		t.Errorf("code = %q, muốn %q", appErr.Code, apperr.CodeUnavailable)
	}
	if waited := time.Since(start); waited > 5*time.Second {
		t.Errorf("chờ %v mới trả lỗi, muốn dừng ở hạn transaction", waited)
	}
	tx.Rollback()
	f.wantNothingCreated(t)
}
