package server_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/awesome-academy/quoi_golang/notification-service/internal/server"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/testutil"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

type fakeBroker bool

func (f fakeBroker) Connected() bool { return bool(f) }

func health(t *testing.T, d server.Deps) (int, server.HealthResponse) {
	t.Helper()
	rec := httptest.NewRecorder()
	server.New(d).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	var body server.HealthResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %s: %v", rec.Body, err)
	}
	return rec.Code, body
}

// DB lỗi → 503 (không xử lý được event); mất RabbitMQ → 200 "degraded" (service tự nối lại, không cần khởi động lại).
func TestHealth_States(t *testing.T) {
	cases := []struct {
		name   string
		deps   server.Deps
		status int
		want   server.HealthResponse
	}{
		{"đủ", server.Deps{DB: fakeDB{}, Broker: fakeBroker(true)}, http.StatusOK,
			server.HealthResponse{Status: "ok", DB: "ok", RabbitMQ: "ok"}},
		{"mất RabbitMQ", server.Deps{DB: fakeDB{}, Broker: fakeBroker(false)}, http.StatusOK,
			server.HealthResponse{Status: "degraded", DB: "ok", RabbitMQ: "down"}},
		{"mất DB", server.Deps{DB: fakeDB{err: errors.New("down")}, Broker: fakeBroker(true)}, http.StatusServiceUnavailable,
			server.HealthResponse{Status: "down", DB: "down", RabbitMQ: "ok"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if code, body := health(t, tc.deps); code != tc.status || body != tc.want {
				t.Fatalf("%d %+v; muốn %d %+v", code, body, tc.status, tc.want)
			}
		})
	}
}

// Với Postgres thật (pool của DB test), DB báo ok.
func TestHealth_RealDatabase(t *testing.T) {
	if code, body := health(t, server.Deps{DB: testutil.Pool(t), Broker: fakeBroker(true)}); code != http.StatusOK ||
		body.DB != "ok" {
		t.Fatalf("%d %+v", code, body)
	}
}
