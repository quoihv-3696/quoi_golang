package services_test

import (
	"errors"
	"testing"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
)

// COMMIT lỗi (kết quả không rõ): tệp đã lưu được giữ cho job dọn, không xóa. Hồ sơ thì không có (giả lập hoàn tác).
func TestSubmit_CommitFailureKeepsFiles(t *testing.T) {
	f := newSubmitFixture(t, oneMiB)
	files, err := storage.NewLocal(f.dir, oneMiB)
	must(t, err)
	svc := services.NewApplicationSubmitService(repository.NewApplicationStore(withFailingCommit(t, f.db)), files,
		services.NewActivityLogService(repository.NewActivityLogRepository(f.db)), f.emails)
	_, err = svc.Submit(asCitizen(f.citizen), f.citizen, f.service.ID, validFormData, "", "", validParts())
	if !errors.Is(err, errFakeCommit) {
		t.Fatalf("lỗi %v; muốn lỗi COMMIT", err)
	}
	if got := len(f.storedFiles(t)); got != 3 {
		t.Errorf("còn %d tệp sau COMMIT lỗi; muốn 3 (giữ)", got)
	}
}

func TestSupplement_CommitFailureKeepsFiles(t *testing.T) {
	f := newMyAppFixture(t)
	f.requireSupplement(t)
	files, err := storage.NewLocal(f.dir, oneMiB)
	must(t, err)
	my := services.NewMyApplicationService(repository.NewApplicationStore(withFailingCommit(t, f.db)), files,
		services.NewActivityLogService(repository.NewActivityLogRepository(f.db)))
	app, err := my.CheckSupplement(asCitizen(f.citizen), f.citizen.ID, f.app.Code)
	must(t, err)
	if _, err = my.Supplement(asCitizen(f.citizen), f.citizen.ID, app, "bổ sung", supplementParts()); !errors.Is(err, errFakeCommit) {
		t.Fatalf("lỗi %v; muốn lỗi COMMIT", err)
	}
	if got := len(f.storedFiles(t)); got != 3+2 {
		t.Errorf("có %d tệp; muốn 5 (3 tệp nộp + 2 tệp bổ sung được giữ)", got)
	}
	var n int64
	f.db.Model(&models.ApplicationDocument{}).Where("kind = ?", models.DocumentSupplement).Count(&n)
	if n != 0 {
		t.Errorf("có %d tài liệu bổ sung dù COMMIT không thành công", n)
	}
}

func TestWorkflowUploadResponse_CommitFailureKeepsFiles(t *testing.T) {
	f := newWorkflowFixture(t)
	files, err := storage.NewLocal(f.dir, oneMiB)
	must(t, err)
	wf := services.NewApplicationWorkflowService(repository.NewApplicationStore(withFailingCommit(t, f.db)), files, f.activity, f.emails)
	if _, err = wf.UploadResponse(as(f.staff), f.staff, f.app.ID, "", supplementParts()); !errors.Is(err, errFakeCommit) {
		t.Fatalf("lỗi %v; muốn lỗi COMMIT", err)
	}
	if got := len(f.storedFiles(t)); got != 3+2 {
		t.Errorf("có %d tệp; muốn 5 (giữ tệp phản hồi)", got)
	}
}

// Lỗi sau bước tải tài liệu nhưng trước COMMIT (ghi lịch sử hỏng): rollback chắc chắn nên tệp phản hồi bị xóa — cờ
// reachedCommit chỉ bật khi callback của transaction chạy hết.
func TestWorkflowUploadResponse_ErrorBeforeCommitDeletesFiles(t *testing.T) {
	f := newWorkflowFixture(t)
	errHistory := errors.New("ghi lịch sử hỏng")
	must(t, f.db.Callback().Create().Before("gorm:create").Register("test:fail_history", func(tx *gorm.DB) {
		if tx.Statement.Table == "application_histories" {
			_ = tx.AddError(errHistory)
		}
	}))
	files, err := storage.NewLocal(f.dir, oneMiB)
	must(t, err)
	wf := services.NewApplicationWorkflowService(repository.NewApplicationStore(f.db), files, f.activity, f.emails)
	if _, err = wf.UploadResponse(as(f.staff), f.staff, f.app.ID, "", supplementParts()); !errors.Is(err, errHistory) {
		t.Fatalf("lỗi %v; muốn lỗi ghi lịch sử", err)
	}
	if got := len(f.storedFiles(t)); got != 3 {
		t.Errorf("có %d tệp; muốn 3 (xóa tệp phản hồi khi rollback trước COMMIT)", got)
	}
}
