package services_test

import (
	"errors"
	"testing"

	"gorm.io/gorm"
)

// Lỗi ở bước ghi nằm sau INSERT hồ sơ nhưng trước COMMIT: transaction rollback chắc chắn nên mọi tệp vừa lưu phải bị xóa
// (cờ reachedCommit chỉ bật khi callback transaction chạy hết), và không để lại hồ sơ / thông báo / email.
func TestSubmit_ErrorBeforeCommitDeletesFiles(t *testing.T) {
	for _, table := range []string{"application_documents", "application_histories", "notifications"} {
		t.Run(table, func(t *testing.T) {
			f := newSubmitFixture(t, oneMiB)
			errWrite := errors.New("ghi " + table + " hỏng")
			must(t, f.db.Callback().Create().Before("gorm:create").Register("test:fail_"+table, func(tx *gorm.DB) {
				if tx.Statement.Table == table {
					_ = tx.AddError(errWrite)
				}
			}))
			if _, err := f.submit(validFormData, validParts()); !errors.Is(err, errWrite) {
				t.Fatalf("lỗi %v; muốn lỗi ghi %s", err, table)
			}
			f.wantNothingCreated(t)
		})
	}
}
