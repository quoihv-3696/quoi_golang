package services_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"gorm.io/gorm"
)

var errFakeCommit = errors.New("COMMIT lỗi giả lập")

// commitFailPool bọc kết nối thật: transaction chạy bình thường nhưng COMMIT trả lỗi (và hoàn tác thật), như khi mất
// kết nối đúng lúc COMMIT mà client không biết kết quả. Dùng để kiểm tệp được giữ khi kết quả không rõ.
type commitFailPool struct{ gorm.ConnPool }

func (p commitFailPool) BeginTx(ctx context.Context, opts *sql.TxOptions) (gorm.ConnPool, error) {
	tx, err := p.ConnPool.(gorm.TxBeginner).BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	return &commitFailTx{tx}, nil
}

type commitFailTx struct{ gorm.ConnPool }

func (t *commitFailTx) Commit() error {
	_ = t.ConnPool.(gorm.TxCommitter).Rollback()
	return errFakeCommit
}

func (t *commitFailTx) Rollback() error { return t.ConnPool.(gorm.TxCommitter).Rollback() }

// withFailingCommit trả bản sao của db mà mọi transaction đều lỗi lúc COMMIT.
func withFailingCommit(t *testing.T, db *gorm.DB) *gorm.DB {
	t.Helper()
	g := db.Session(&gorm.Session{Context: context.Background()})
	g.Statement.ConnPool = commitFailPool{db.Statement.ConnPool}
	return g
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
