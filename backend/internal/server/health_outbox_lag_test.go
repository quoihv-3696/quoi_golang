package server_test

import (
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/server"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// outbox_lag_seconds là tuổi event chờ publish lâu nhất: 0 khi outbox rỗng / đã publish hết, tăng khi relay không đẩy được.
func TestServer_HealthReportsOutboxLag(t *testing.T) {
	db := testutil.DB(t)
	e := server.New(server.Deps{DB: db, MaxUploadBytes: 1 << 20})
	lag := func() float64 {
		t.Helper()
		res := testutil.Do(t, e, http.MethodGet, "/api/health")
		v, ok := res.JSON["outbox_lag_seconds"].(float64)
		if res.Status != http.StatusOK || res.JSON["status"] != "ok" || !ok {
			t.Fatalf("GET /api/health = %d %s", res.Status, res.Body)
		}
		return v
	}
	if got := lag(); got != 0 {
		t.Fatalf("outbox rỗng: outbox_lag_seconds = %v; muốn 0", got)
	}

	ev := &models.OutboxEvent{Aggregate: "test", AggregateID: "1", Type: "a.created", Payload: models.JSON(`{}`)}
	if err := db.Create(ev).Error; err != nil {
		t.Fatal(err)
	}
	db.Exec("UPDATE outbox_events SET created_at = now() - interval '90 seconds' WHERE id = ?", ev.ID)
	if got := lag(); got < 90 || got > 95 {
		t.Fatalf("event chờ 90s: outbox_lag_seconds = %v", got)
	}
	db.Exec("UPDATE outbox_events SET published_at = now() WHERE id = ?", ev.ID)
	if got := lag(); got != 0 {
		t.Fatalf("đã publish hết: outbox_lag_seconds = %v; muốn 0", got)
	}
}

// Không đo được độ trễ outbox (bảng không đọc được) thì health vẫn 200 ok và bỏ trường outbox_lag_seconds: lỗi ở đây
// không được làm orchestrator coi instance là chết.
func TestServer_HealthOmitsOutboxLagWhenQueryFails(t *testing.T) {
	db := testutil.DB(t)
	e := server.New(server.Deps{DB: db, MaxUploadBytes: 1 << 20})
	if err := db.Exec("ALTER TABLE outbox_events RENAME TO outbox_events_hidden").Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec("ALTER TABLE outbox_events_hidden RENAME TO outbox_events") })

	res := testutil.Do(t, e, http.MethodGet, "/api/health")
	if _, has := res.JSON["outbox_lag_seconds"]; res.Status != http.StatusOK || res.JSON["status"] != "ok" || has {
		t.Fatalf("GET /api/health khi không đo được lag = %d %s; muốn 200 ok, không có outbox_lag_seconds", res.Status, res.Body)
	}
}
