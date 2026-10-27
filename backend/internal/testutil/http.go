package testutil

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type Response struct {
	Status int
	Header http.Header
	Body   string
	// JSON là body đã giải mã khi body là một JSON object; nil với HTML hoặc body rỗng.
	JSON map[string]any
}

type Option func(*http.Request) *http.Request

func WithJSON(body string) Option {
	return func(r *http.Request) *http.Request {
		r.Body = io.NopCloser(strings.NewReader(body))
		r.ContentLength = int64(len(body))
		r.Header.Set("Content-Type", "application/json")
		return r
	}
}

func WithBearer(token string) Option {
	return func(r *http.Request) *http.Request {
		r.Header.Set("Authorization", "Bearer "+token)
		return r
	}
}

// Do gửi request vào handler (không mở cổng mạng) và trả về response đã đọc.
func Do(t *testing.T, h http.Handler, method, path string, opts ...Option) Response {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	for _, opt := range opts {
		req = opt(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	res := Response{Status: rec.Code, Header: rec.Header(), Body: rec.Body.String()}
	if strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") && rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &res.JSON); err != nil {
			t.Fatalf("%s %s: body không phải JSON object: %q", method, path, res.Body)
		}
	}
	return res
}
