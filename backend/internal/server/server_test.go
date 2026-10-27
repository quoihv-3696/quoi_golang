package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/server"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func TestServer_HealthAndDocs(t *testing.T) {
	e := server.New(server.Deps{DB: testutil.DB(t), MaxUploadBytes: 1 << 20})

	res := testutil.Do(t, e, http.MethodGet, "/api/health")
	if res.Status != http.StatusOK || res.JSON["status"] != "ok" || res.JSON["database"] != "ok" {
		t.Errorf("GET /api/health = %d %s; muốn 200 ok", res.Status, res.Body)
	}
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type /api/health = %q, muốn application/json", ct)
	}

	res = testutil.Do(t, e, http.MethodGet, "/docs")
	if res.Status != http.StatusOK || !strings.Contains(res.Body, "swagger-ui") || !strings.Contains(res.Body, "/docs/swagger.json") {
		t.Errorf("GET /docs = %d, muốn trang Swagger UI đọc /docs/swagger.json", res.Status)
	}

	res = testutil.Do(t, e, http.MethodGet, "/docs/swagger.json")
	var spec struct {
		Swagger  string         `json:"swagger"`
		BasePath string         `json:"basePath"`
		Paths    map[string]any `json:"paths"`
	}
	if err := json.Unmarshal([]byte(res.Body), &spec); err != nil {
		t.Fatalf("swagger.json không phải JSON: %v", err)
	}
	if res.Status != http.StatusOK || spec.Swagger != "2.0" || spec.BasePath != "/api" || spec.Paths["/health"] == nil {
		t.Errorf("swagger.json: %d swagger=%q basePath=%q paths=%v", res.Status, spec.Swagger, spec.BasePath, spec.Paths)
	}
}

func TestServer_UnknownRouteUsesErrorFormat(t *testing.T) {
	e := server.New(server.Deps{DB: testutil.DB(t)})
	res := testutil.Do(t, e, http.MethodGet, "/api/khong-ton-tai")
	body, _ := res.JSON["error"].(map[string]any)
	if res.Status != http.StatusNotFound || body["code"] != apperr.CodeNotFound {
		t.Errorf("= %d %s; muốn 404 not_found", res.Status, res.Body)
	}
}

func TestServer_HealthReportsDatabaseDown(t *testing.T) {
	db := testutil.DB(t)
	e := server.New(server.Deps{DB: db})
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	_ = sqlDB.Close()

	res := testutil.Do(t, e, http.MethodGet, "/api/health")
	body, _ := res.JSON["error"].(map[string]any)
	if res.Status != http.StatusServiceUnavailable || body["code"] != apperr.CodeUnavailable {
		t.Errorf("= %d %s; muốn 503 service_unavailable", res.Status, res.Body)
	}
}

func TestServer_BodyLimit(t *testing.T) {
	const perFile = 1024
	e := server.New(server.Deps{DB: testutil.DB(t), MaxUploadBytes: perFile})
	limit := perFile*server.MaxFilesPerRequest + 1<<20

	req := httptest.NewRequest(http.MethodPost, "/api/health", strings.NewReader(strings.Repeat("x", limit+1)))
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(rec.Body.String(), apperr.CodeTooLarge) {
		t.Errorf("body vượt %d byte: %d %s; muốn 413 payload_too_large", limit, rec.Code, rec.Body.String())
	}

	// Đúng bằng giới hạn thì không bị chặn: GET health (DB đang sống) phải vẫn 200.
	req = httptest.NewRequest(http.MethodGet, "/api/health", strings.NewReader(strings.Repeat("x", limit)))
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("body đúng %d byte: %d %s; muốn 200", limit, rec.Code, rec.Body.String())
	}
}
