package testutil

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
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

// WithCookie gửi cookie như trình duyệt (vd. admin_token của admin UI).
func WithCookie(name, value string) Option {
	return func(r *http.Request) *http.Request {
		r.AddCookie(&http.Cookie{Name: name, Value: value})
		return r
	}
}

// WithHeader đặt một header bất kỳ (vd. X-Forwarded-For giả để kiểm server không tin nó).
func WithHeader(name, value string) Option {
	return func(r *http.Request) *http.Request {
		r.Header.Set(name, value)
		return r
	}
}

// WithRemoteAddr đổi địa chỉ kết nối (IP:port) của request; mặc định httptest dùng 192.0.2.1:1234.
func WithRemoteAddr(addr string) Option {
	return func(r *http.Request) *http.Request {
		r.RemoteAddr = addr
		return r
	}
}

// MultipartFile là một tệp trong form của WithMultipart; cùng Field hai lần là hai tệp trong một ô.
type MultipartFile struct {
	Field, FileName string
	Content         []byte
}

// WithMultipart dựng body multipart/form-data gồm các trường chữ và các tệp.
func WithMultipart(t *testing.T, values map[string]string, files ...MultipartFile) Option {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for name, value := range values {
		if err := w.WriteField(name, value); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range files {
		part, err := w.CreateFormFile(f.Field, f.FileName)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(f.Content); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return func(r *http.Request) *http.Request {
		r.Body = io.NopCloser(&body)
		r.ContentLength = int64(body.Len())
		r.Header.Set("Content-Type", w.FormDataContentType())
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
