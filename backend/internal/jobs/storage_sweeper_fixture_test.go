package jobs

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

type fixture struct {
	db      *gorm.DB
	root    string
	sweeper *StorageSweeper
	service *models.ServiceType
}

// hexName trả tên 32 ký tự hex đúng mẫu storage sinh ra.
func hexName(n int) string { return fmt.Sprintf("%032x", n) }

func itoa(n uint) string { return strconv.FormatUint(uint64(n), 10) }

func newFixture(t *testing.T) *fixture {
	t.Helper()
	db := testutil.DB(t)
	root := t.TempDir()
	dept := testutil.Department(t, db, "TP")
	return &fixture{
		db: db, root: root, sweeper: NewStorageSweeper(db, root),
		service: testutil.ServiceType(t, db, "KS", dept.ID),
	}
}

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func captureLogs(t *testing.T) *syncBuf {
	t.Helper()
	buf := &syncBuf{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelInfo})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return buf
}

// writeFile tạo tệp trong root với mtime cách đây age.
func writeFile(t *testing.T, root, rel string, age time.Duration) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	mt := time.Now().Add(-age)
	if err := os.Chtimes(full, mt, mt); err != nil {
		t.Fatal(err)
	}
}

func exists(root, rel string) bool {
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil
}

// addDocument tạo hồ sơ (kể cả đã xóa mềm nếu softDeleted) kèm một dòng tài liệu trỏ tới path.
func addDocument(t *testing.T, fx *fixture, path string, softDeleted bool) uint {
	t.Helper()
	app := testutil.Application(t, fx.db, fx.service, nil, false)
	if softDeleted {
		if err := fx.db.Delete(app).Error; err != nil {
			t.Fatal(err)
		}
	}
	doc := models.ApplicationDocument{ApplicationID: app.ID, Kind: models.DocumentSubmission, FileName: "a.pdf", StoragePath: path, MimeType: "application/pdf", SizeBytes: 1}
	if err := fx.db.Create(&doc).Error; err != nil {
		t.Fatal(err)
	}
	return doc.ID
}

func holdLock(t *testing.T, conn *sql.Conn) {
	t.Helper()
	var ok bool
	if err := conn.QueryRowContext(context.Background(), "SELECT pg_try_advisory_lock($1)", sweepLockKey).Scan(&ok); err != nil || !ok {
		t.Fatalf("không giữ được khóa: ok=%v err=%v", ok, err)
	}
}
