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

type fakeEmail struct {
	topologyOK bool
	depth      int
	depthOK    bool
}

func (f fakeEmail) TopologyOK() bool      { return f.topologyOK }
func (f fakeEmail) DLQDepth() (int, bool) { return f.depth, f.depthOK }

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
			server.HealthResponse{Status: "ok", DB: "ok", RabbitMQ: "ok", Topology: "ok"}},
		{"mất RabbitMQ", server.Deps{DB: fakeDB{}, Broker: fakeBroker(false)}, http.StatusOK,
			server.HealthResponse{Status: "degraded", DB: "ok", RabbitMQ: "down", Topology: "ok"}},
		{"mất DB", server.Deps{DB: fakeDB{err: errors.New("down")}, Broker: fakeBroker(true)}, http.StatusServiceUnavailable,
			server.HealthResponse{Status: "down", DB: "down", RabbitMQ: "ok", Topology: "ok"}},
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

// Email: độ sâu DLQ hiện khi đọc được và RabbitMQ nối; mất RabbitMQ thì bỏ trường; topology lệch → "error" + status "degraded" (vẫn 200).
func TestHealth_EmailStatus(t *testing.T) {
	cases := []struct {
		name      string
		broker    bool
		email     fakeEmail
		wantDepth *int
		wantTopo  string
		want      string // status; rỗng = "ok"
	}{
		{"có DLQ", true, fakeEmail{topologyOK: true, depth: 3, depthOK: true}, new(3), "ok", ""},
		{"DLQ rỗng vẫn hiện 0", true, fakeEmail{topologyOK: true, depthOK: true}, new(0), "ok", ""},
		{"không đọc được DLQ", true, fakeEmail{topologyOK: true}, nil, "ok", ""},
		{"mất RabbitMQ", false, fakeEmail{topologyOK: true, depth: 9, depthOK: true}, nil, "ok", ""},
		{"topology lỗi", true, fakeEmail{depth: 1, depthOK: true}, new(1), "error", "degraded"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, body := health(t, server.Deps{DB: fakeDB{}, Broker: fakeBroker(tc.broker), Email: tc.email})
			wantStatus := tc.want
			if wantStatus == "" {
				wantStatus = "ok"
				if !tc.broker {
					wantStatus = "degraded"
				}
			}
			if code != http.StatusOK || body.Topology != tc.wantTopo || body.Status != wantStatus {
				t.Fatalf("%d %+v", code, body)
			}
			if (body.EmailDLQDepth == nil) != (tc.wantDepth == nil) || (tc.wantDepth != nil && *body.EmailDLQDepth != *tc.wantDepth) {
				t.Fatalf("email_dlq_depth = %v; muốn %v", body.EmailDLQDepth, tc.wantDepth)
			}
		})
	}
}

type fakeRealtime int

func (f fakeRealtime) Count() int { return int(f) }

// ws_connections hiện số socket khi gateway được gắn; không gắn thì bỏ trường.
func TestHealth_WSConnections(t *testing.T) {
	_, body := health(t, server.Deps{DB: fakeDB{}, Broker: fakeBroker(true), Realtime: fakeRealtime(3)})
	if body.WSConnections == nil || *body.WSConnections != 3 {
		t.Fatalf("ws_connections = %v; muốn 3", body.WSConnections)
	}
	if _, body = health(t, server.Deps{DB: fakeDB{}, Broker: fakeBroker(true)}); body.WSConnections != nil {
		t.Fatalf("ws_connections = %v; muốn bỏ trống", *body.WSConnections)
	}
}
