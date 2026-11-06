package server_test

import (
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

const (
	idemKey1 = "6f1c1c0e-5b7e-4f6e-9d55-0b1b2a3c4d5e"
	idemKey2 = "7a2d2d1f-6c8f-4a7f-8e66-1c2c3b4d5e6f"
)

func (a submitAPI) postKey(t *testing.T, key string, values map[string]string, files ...testutil.MultipartFile) testutil.Response {
	t.Helper()
	opts := []testutil.Option{testutil.WithBearer(a.token), testutil.WithHeader("Idempotency-Key", key)}
	if values != nil {
		opts = append(opts, testutil.WithMultipart(t, values, files...))
	}
	return testutil.Do(t, a.e, http.MethodPost, submitPath, opts...)
}

// Lần hai cùng key: 201 replay, header Idempotent-Replayed, không đọc body (không gửi body cũng được), không tạo thêm.
func TestApplicationIdempotencyAPI_ReplayWithoutReadingBody(t *testing.T) {
	a := newSubmitAPI(t, 1<<20)
	first := a.postKey(t, idemKey1, a.values(apiFormData), twoFiles()...)
	if first.Status != http.StatusCreated || first.Header.Get("Idempotent-Replayed") != "" {
		t.Fatalf("lần 1: %d %v %s", first.Status, first.Header, first.Body)
	}
	a.emails.Wait()
	second := a.postKey(t, idemKey1, nil) // không có body multipart: nếu handler đọc body sẽ 400
	if second.Status != http.StatusCreated || second.Header.Get("Idempotent-Replayed") != "true" ||
		second.JSON["code"] != first.JSON["code"] || second.JSON["id"] != first.JSON["id"] {
		t.Fatalf("lần 2: %d %v %s", second.Status, second.Header, second.Body)
	}
	// Payload khác vẫn trả hồ sơ đã tạo.
	third := a.postKey(t, idemKey1, a.values(`{"full_name":"Người khác","ct01":"file_1"}`), twoFiles()[0])
	if third.Status != http.StatusCreated || third.JSON["code"] != first.JSON["code"] {
		t.Errorf("lần 3: %d %s", third.Status, third.Body)
	}
	if n := a.applications(t); n != 1 || a.storedFiles(t) != 2 {
		t.Errorf("%d hồ sơ, %d tệp; muốn 1 và 2", n, a.storedFiles(t))
	}
}

func TestApplicationIdempotencyAPI_InvalidKeyIs400AndDifferentKeysCreateTwo(t *testing.T) {
	a := newSubmitAPI(t, 1<<20)
	for _, bad := range []string{"abc", "6f1c1c0e5b7e4f6e9d550b1b2a3c4d5e", idemKey1 + "x"} {
		res := a.postKey(t, bad, a.values(apiFormData), twoFiles()...)
		if res.Status != http.StatusBadRequest {
			t.Errorf("key %q: %d %s; muốn 400", bad, res.Status, res.Body)
		}
	}
	if n := a.applications(t); n != 0 || a.storedFiles(t) != 0 {
		t.Fatalf("key sai vẫn tạo %d hồ sơ, %d tệp", n, a.storedFiles(t))
	}
	for _, key := range []string{idemKey1, idemKey2} {
		if res := a.postKey(t, key, a.values(apiFormData), twoFiles()...); res.Status != http.StatusCreated {
			t.Fatalf("key %s: %d %s", key, res.Status, res.Body)
		}
	}
	if n := a.applications(t); n != 2 {
		t.Errorf("có %d hồ sơ; muốn 2", n)
	}
}

// Key chỉ có nghĩa trong phạm vi một công dân: công dân khác gửi cùng key vẫn tạo hồ sơ riêng.
func TestApplicationIdempotencyAPI_KeyScopedPerCitizen(t *testing.T) {
	a := newMyAppAPI(t)
	if res := a.postKey(t, idemKey1, a.values(apiFormData), twoFiles()...); res.Status != http.StatusCreated {
		t.Fatalf("công dân 1: %d %s", res.Status, res.Body)
	}
	other := a.otherCitizenToken(t)
	res := testutil.Do(t, a.e, http.MethodPost, submitPath, testutil.WithBearer(other),
		testutil.WithHeader("Idempotency-Key", idemKey1), testutil.WithMultipart(t, a.values(apiFormData), twoFiles()...))
	if res.Status != http.StatusCreated || res.Header.Get("Idempotent-Replayed") != "" {
		t.Errorf("công dân 2: %d %v %s", res.Status, res.Header, res.Body)
	}
	var n int64
	a.db.Model(&models.Application{}).Where("idempotency_key = ?", idemKey1).Count(&n)
	if n != 2 {
		t.Errorf("có %d hồ sơ mang key; muốn 2 (mỗi công dân một)", n)
	}
}
