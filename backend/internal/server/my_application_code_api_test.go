package server_test

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// malformedCodes là mã sai dạng (có NUL / CR LF / chữ thường / thiếu số / ký tự lạ): phải là 404 như mã không có, không
// được chạm DB (NUL làm PostgreSQL báo 22021 → 500).
var malformedCodes = []string{
	"HS-20261020-000001%00", "%00", "HS-%00-000001", "HS-20261020-000001%0d%0a", "hs-20261020-000001", "HS-2026-1",
	"HS-20261020-00001", "HS-20261020-000001x", "HS-20261020-000001%20", "..%2F..%2Fme", "HS-2026102a-000001",
}

func TestMyApplicationAPI_MalformedCodeIs404OnAllRoutes(t *testing.T) {
	a := newMyAppAPI(t)
	a.requireSupplement(t)
	for _, code := range malformedCodes {
		base := myAppsPath + "/" + code
		for name, res := range map[string]testutil.Response{
			"detail":     a.get(t, a.token, base),
			"download":   a.get(t, a.token, base+"/documents/1"),
			"supplement": testutil.Do(t, a.e, http.MethodPost, base+"/supplements", testutil.WithBearer(a.token), testutil.WithMultipart(t, nil, supplementFile())),
		} {
			if res.Status != http.StatusNotFound || errorCode(res) != "not_found" {
				t.Errorf("%s với mã %q: %d %s; muốn 404 not_found", name, code, res.Status, res.Body)
			}
		}
	}
}

// Chủ hồ sơ và trạng thái được kiểm trước khi đọc body: body không phải multipart vẫn nhận 404 (mã của người khác) hoặc
// 409 (sai trạng thái) thay vì 400, chứng tỏ server chưa đọc body.
func TestMyApplicationAPI_OwnershipAndStateCheckedBeforeReadingBody(t *testing.T) {
	a := newMyAppAPI(t)
	post := func(token string) testutil.Response {
		return testutil.Do(t, a.e, http.MethodPost, a.appPath("/supplements"), testutil.WithBearer(token), testutil.WithJSON(`{}`))
	}
	if res := post(a.token); res.Status != http.StatusConflict { // đang received
		t.Errorf("sai trạng thái: %d %s; muốn 409", res.Status, res.Body)
	}
	a.requireSupplement(t)
	if res := post(a.otherCitizenToken(t)); res.Status != http.StatusNotFound {
		t.Errorf("mã của người khác: %d %s; muốn 404", res.Status, res.Body)
	}
	if res := post(a.token); res.Status != http.StatusBadRequest {
		t.Errorf("đúng chủ, body không phải multipart: %d %s; muốn 400", res.Status, res.Body)
	}
}

// Không có nơi lưu tệp: hồ sơ không có vẫn là 404 (kiểm chủ trước 503).
func TestMyApplicationAPI_WithoutStorageChecksOwnershipFirst(t *testing.T) {
	s := newAuthServer(t, nil)
	token, _ := s.registerAndLogin(t)
	res := testutil.Do(t, s.e, http.MethodPost, myAppsPath+"/HS-20261020-000001/supplements", testutil.WithBearer(token),
		testutil.WithMultipart(t, nil, supplementFile()))
	if res.Status != http.StatusNotFound {
		t.Errorf("supplement hồ sơ không có: %d %s; muốn 404", res.Status, res.Body)
	}
}

func TestMyApplicationAPI_SupplementAcceptsMaxFilesAndRejectsOneMore(t *testing.T) {
	a := newMyAppAPI(t)
	a.requireSupplement(t)
	files := func(n int) []testutil.MultipartFile {
		out := make([]testutil.MultipartFile, n)
		for i := range out {
			out[i] = testutil.MultipartFile{Field: "file_" + strconv.Itoa(i+1), FileName: "bs.pdf", Content: testutil.PDF(50)}
		}
		return out
	}
	res := a.supplement(t, a.token, nil, files(11)...)
	if res.Status != http.StatusUnprocessableEntity || a.storedFiles(t) != 2 {
		t.Fatalf("11 tệp: %d %s, %d tệp trên đĩa; muốn 422 và 2", res.Status, res.Body, a.storedFiles(t))
	}
	res = a.supplement(t, a.token, nil, files(10)...)
	if res.Status != http.StatusOK || a.storedFiles(t) != 12 {
		t.Errorf("10 tệp: %d %s, %d tệp trên đĩa; muốn 200 và 12", res.Status, res.Body, a.storedFiles(t))
	}
}

func TestMyApplicationAPI_OversizedRawNoteIs422(t *testing.T) {
	a := newMyAppAPI(t)
	a.requireSupplement(t)
	res := a.supplement(t, a.token, map[string]string{"note": repeat("x", 17<<10)}, supplementFile())
	fields, _ := res.JSON["error"].(map[string]any)["fields"].(map[string]any)
	if res.Status != http.StatusUnprocessableEntity || fields["note"] == nil {
		t.Errorf("note 17KB: %d %s; muốn 422 ở note", res.Status, res.Body)
	}
}
