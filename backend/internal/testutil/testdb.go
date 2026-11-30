package testutil

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/awesome-academy/quoi_golang/backend/internal/database"
)

const (
	defaultTestDSN = "postgres://public_service:public_service@localhost:5434/public_service_test?sslmode=disable"
	lockKey        = 20261027
)

// dataTables là mọi bảng dữ liệu; application_statuses là bảng tra cứu nên không xóa.
const dataTables = "citizens, staff_accounts, departments, service_categories, service_types, service_assignments, " +
	"applications, application_documents, application_histories, notifications, activity_logs, refresh_tokens, outbox_events, chat_threads, chat_participants, chat_messages, digest_runs"

// DB trả về DB test đã migrate, đã xóa sạch dữ liệu và có sẵn 5 trạng thái hồ sơ.
// Giữ advisory lock suốt test để các package test chạy song song không giẫm lên nhau.
// Chỉ gọi một lần trong mỗi test, kể cả trong subtest t.Parallel: lần gọi thứ hai chờ lock
// mà lần đầu đang giữ nên test bị treo.
func DB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := DSN()

	db, err := database.Open(dsn, logger.Silent)
	if err != nil {
		t.Fatalf("không kết nối được DB test %s: %v\nĐã chạy `make up` chưa? Báo database \"public_service_test\" does not exist thì tạo: docker compose exec postgres psql -U public_service -c 'CREATE DATABASE public_service_test OWNER public_service' (đừng down -v: xóa hết dữ liệu dev).", redactDSN(dsn), err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", lockKey); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = conn.ExecContext(ctx, "SELECT pg_advisory_unlock($1)", lockKey)
		_ = conn.Close()
		_ = sqlDB.Close()
	})

	var name string
	if err := db.Raw("SELECT current_database()").Scan(&name).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(name, "_test") {
		t.Fatalf("DB %q không có đuôi _test: test sẽ xóa sạch dữ liệu nên từ chối chạy. Kiểm tra TEST_DATABASE_URL.", name)
	}

	if err := database.Migrate(dsn); err != nil {
		t.Fatalf("migrate DB test: %v", err)
	}
	if err := db.Exec("TRUNCATE " + dataTables + " RESTART IDENTITY CASCADE").Error; err != nil {
		t.Fatalf("dọn DB test: %v", err)
	}
	if err := db.Exec("ALTER SEQUENCE " + database.ApplicationCodeSequence + " RESTART").Error; err != nil {
		t.Fatalf("reset sequence mã hồ sơ: %v", err)
	}
	if err := database.SeedStatuses(db); err != nil {
		t.Fatal(err)
	}
	return db
}

// DSN là chuỗi kết nối DB test: TEST_DATABASE_URL, mặc định DB _test của docker-compose.
func DSN() string {
	if dsn := os.Getenv("TEST_DATABASE_URL"); dsn != "" {
		return dsn
	}
	return defaultTestDSN
}

// redactDSN che mật khẩu trong DSN trước khi in ra log test.
func redactDSN(dsn string) string {
	u, err := url.Parse(dsn)
	if err != nil {
		return "(TEST_DATABASE_URL)"
	}
	return u.Redacted()
}

// RequireOK dừng test nếu câu lệnh GORM của phần dựng dữ liệu lỗi (không để lỗi bị nuốt rồi test sai lý do).
func RequireOK(t *testing.T, tx *gorm.DB) {
	t.Helper()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
}
