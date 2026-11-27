// Package testutil gồm hạ tầng thật cho test của notification-service: Postgres (DB notification_service_test). Helper
// RabbitMQ (URL test, proxy TCP) dùng chung ở events/rabbitmq/rabbittest.
package testutil

import (
	"context"
	"os"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/awesome-academy/quoi_golang/notification-service/internal/database"
)

const defaultTestDatabaseURL = "postgres://public_service:public_service@localhost:5434/notification_service_test?sslmode=disable"

var (
	migrateOnce sync.Once
	migrateErr  error
)

// DatabaseURL là DB test (TEST_DATABASE_URL, mặc định DB notification_service_test của docker-compose).
func DatabaseURL() string {
	if url := os.Getenv("TEST_DATABASE_URL"); url != "" {
		return url
	}
	return defaultTestDatabaseURL
}

// Pool mở pool tới DB test đã migrate (một lần mỗi process) và đóng khi test xong.
func Pool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := DatabaseURL()
	migrateOnce.Do(func() { migrateErr = database.Migrate(url) })
	if migrateErr != nil {
		t.Fatalf("migrate DB test: %v (đã chạy `make up && make db-create` chưa?)", migrateErr)
	}
	pool, err := database.Open(context.Background(), url)
	if err != nil {
		t.Fatalf("mở DB test: %v (đã chạy `make up && make db-create` chưa?)", err)
	}
	t.Cleanup(pool.Close)
	return pool
}
