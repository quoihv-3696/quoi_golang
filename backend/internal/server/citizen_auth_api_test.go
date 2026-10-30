package server_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/server"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

const registerBody = `{"citizen_id_number":"001090000123","password":"mat-khau-manh","full_name":"Nguyễn Văn An",
	"date_of_birth":"1990-05-20","gender":"male","permanent_address":"Hà Nội","phone":"0912345678","email":"an@example.com"}`

type authServer struct {
	e   *echo.Echo
	db  *gorm.DB
	jwt *auth.JWT
}

// testJWTSecret là secret của server test; test tự ký token (vd. token đã hết hạn) bằng secret này.
const testJWTSecret = "test-secret-at-least-32-characters-long"

// newAuthServer dựng server với DB / Redis test; blacklist nil thì dùng Redis test, opts chỉnh thêm Deps (vd. Redis sập).
func newAuthServer(t *testing.T, blacklist auth.TokenBlacklist, opts ...func(*server.Deps)) authServer {
	t.Helper()
	db := testutil.DB(t)
	jwt, err := auth.NewJWT(testJWTSecret, auth.TokenTTL)
	if err != nil {
		t.Fatal(err)
	}
	rdb := testutil.Redis(t)
	if blacklist == nil {
		blacklist = auth.NewRedisBlacklist(rdb)
	}
	deps := server.Deps{DB: db, MaxUploadBytes: 1 << 20, JWT: jwt, Blacklist: blacklist,
		LoginThrottle: testutil.LoginThrottle(t, rdb)}
	for _, opt := range opts {
		opt(&deps)
	}
	e := server.New(deps)
	return authServer{e: e, db: db, jwt: jwt}
}

// registerAndLogin đăng ký công dân mẫu rồi đăng nhập, trả token và id.
func (s authServer) registerAndLogin(t *testing.T) (string, uint) {
	t.Helper()
	if res := testutil.Do(t, s.e, http.MethodPost, "/api/auth/register", testutil.WithJSON(registerBody)); res.Status != http.StatusCreated {
		t.Fatalf("đăng ký: %d %s", res.Status, res.Body)
	}
	res := testutil.Do(t, s.e, http.MethodPost, "/api/auth/login",
		testutil.WithJSON(`{"citizen_id_number":"001090000123","password":"mat-khau-manh"}`))
	if res.Status != http.StatusOK {
		t.Fatalf("đăng nhập: %d %s", res.Status, res.Body)
	}
	citizen := res.JSON["citizen"].(map[string]any)
	return res.JSON["token"].(string), uint(citizen["id"].(float64))
}

func errorCode(res testutil.Response) any {
	if body, ok := res.JSON["error"].(map[string]any); ok {
		return body["code"]
	}
	return nil
}

// Luồng demo qua Swagger: đăng ký → đăng nhập → /api/me → đăng xuất → token cũ bị từ chối.
func TestCitizenAuthAPI_RegisterLoginMeLogout(t *testing.T) {
	s := newAuthServer(t, nil)
	token, id := s.registerAndLogin(t)

	res := testutil.Do(t, s.e, http.MethodGet, "/api/me", testutil.WithBearer(token))
	if res.Status != http.StatusOK || res.JSON["citizen_id_number"] != "001090000123" || res.JSON["id"] != float64(id) {
		t.Fatalf("GET /api/me = %d %s", res.Status, res.Body)
	}
	if _, leaked := res.JSON["password_hash"]; leaked {
		t.Fatal("response không được chứa password_hash")
	}

	if res := testutil.Do(t, s.e, http.MethodPost, "/api/auth/logout", testutil.WithBearer(token)); res.Status != http.StatusNoContent {
		t.Fatalf("đăng xuất: %d %s", res.Status, res.Body)
	}
	for _, call := range []struct{ method, path string }{{http.MethodGet, "/api/me"}, {http.MethodPost, "/api/auth/logout"}} {
		if res := testutil.Do(t, s.e, call.method, call.path, testutil.WithBearer(token)); res.Status != http.StatusUnauthorized {
			t.Errorf("%s %s bằng token đã đăng xuất = %d, muốn 401", call.method, call.path, res.Status)
		}
	}
}

func TestCitizenAuthAPI_RegisterAndLoginErrors(t *testing.T) {
	s := newAuthServer(t, nil)
	res := testutil.Do(t, s.e, http.MethodPost, "/api/auth/register",
		testutil.WithJSON(`{"citizen_id_number":"123456789","password":"mat-khau-manh"}`))
	if res.Status != http.StatusUnprocessableEntity || errorCode(res) != "validation_failed" {
		t.Errorf("CCCD 9 số: %d %s; muốn 422 validation_failed", res.Status, res.Body)
	}
	if res := testutil.Do(t, s.e, http.MethodPost, "/api/auth/register", testutil.WithJSON(`{"citizen_id_number":`)); res.Status != http.StatusBadRequest {
		t.Errorf("JSON hỏng: %d %s; muốn 400", res.Status, res.Body)
	}
	s.registerAndLogin(t)
	if res := testutil.Do(t, s.e, http.MethodPost, "/api/auth/register", testutil.WithJSON(registerBody)); res.Status != http.StatusConflict {
		t.Errorf("CCCD trùng: %d %s; muốn 409", res.Status, res.Body)
	}
	// Người khác dùng lại email (khác hoa thường): 409 kèm fields chỉ đúng ô email để form đánh dấu.
	sameEmail := strings.NewReplacer(`"001090000123"`, `"001090000456"`, `"0912345678"`, `"0987654321"`,
		`"an@example.com"`, `"AN@Example.com"`).Replace(registerBody)
	res = testutil.Do(t, s.e, http.MethodPost, "/api/auth/register", testutil.WithJSON(sameEmail))
	errBody, _ := res.JSON["error"].(map[string]any)
	fields, _ := errBody["fields"].(map[string]any)
	if res.Status != http.StatusConflict || errorCode(res) != "conflict" || len(fields) != 1 || fields["email"] == nil {
		t.Errorf("email trùng: %d %s; muốn 409 conflict, fields chỉ có email", res.Status, res.Body)
	}

	wrong := testutil.Do(t, s.e, http.MethodPost, "/api/auth/login",
		testutil.WithJSON(`{"citizen_id_number":"001090000123","password":"sai-mat-khau"}`))
	unknown := testutil.Do(t, s.e, http.MethodPost, "/api/auth/login",
		testutil.WithJSON(`{"citizen_id_number":"001090000999","password":"mat-khau-manh"}`))
	if wrong.Status != http.StatusUnauthorized || unknown.Status != http.StatusUnauthorized || wrong.Body != unknown.Body {
		t.Errorf("sai mật khẩu %d %s / sai CCCD %d %s; muốn cùng 401 cùng thông báo", wrong.Status, wrong.Body, unknown.Status, unknown.Body)
	}
}

func TestCitizenAuthAPI_MeRejectsInvalidSessions(t *testing.T) {
	s := newAuthServer(t, nil)
	token, id := s.registerAndLogin(t)
	staffToken, _, err := s.jwt.Sign(id, auth.TokenStaff, nil) // cùng id nhưng là token cán bộ
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]testutil.Option{
		"không có token":   func(r *http.Request) *http.Request { return r },
		"token cán bộ":     testutil.WithBearer(staffToken),
		"token bị sửa":     testutil.WithBearer(token + "x"),
		"sai kiểu header":  func(r *http.Request) *http.Request { r.Header.Set("Authorization", "Token "+token); return r },
		"token chuỗi rỗng": testutil.WithBearer(""),
	}
	for name, opt := range cases {
		if res := testutil.Do(t, s.e, http.MethodGet, "/api/me", opt); res.Status != http.StatusUnauthorized {
			t.Errorf("%s: GET /api/me = %d %s; muốn 401", name, res.Status, res.Body)
		}
	}

	s.db.Model(&models.Citizen{}).Where("id = ?", id).Update("status", models.AccountLocked)
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/me", testutil.WithBearer(token)); res.Status != http.StatusForbidden || errorCode(res) != "account_locked" {
		t.Errorf("tài khoản bị khóa: GET /api/me = %d %s; muốn 403 account_locked", res.Status, res.Body)
	}
	s.db.Delete(&models.Citizen{ID: id})
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/me", testutil.WithBearer(token)); res.Status != http.StatusUnauthorized {
		t.Errorf("tài khoản đã xóa: GET /api/me = %d; muốn 401", res.Status)
	}
}

// Không kiểm tra được blacklist thì không được cho qua (token có thể đã đăng xuất): trả 503.
// Client chỉ thấy thông báo chung, còn lỗi Redis gốc phải nằm trong log request để điều tra.
func TestCitizenAuthAPI_RedisDownReturns503(t *testing.T) {
	down := auth.NewRedisBlacklist(redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 200 * time.Millisecond}))
	s := newAuthServer(t, down)
	token, _ := s.registerAndLogin(t)
	var logs bytes.Buffer
	s.e.Logger = slog.New(slog.NewJSONHandler(&logs, nil))
	for _, call := range []struct{ method, path string }{{http.MethodGet, "/api/me"}, {http.MethodPost, "/api/auth/logout"}} {
		logs.Reset()
		res := testutil.Do(t, s.e, call.method, call.path, testutil.WithBearer(token))
		if res.Status != http.StatusServiceUnavailable || errorCode(res) != "service_unavailable" {
			t.Errorf("%s %s khi Redis sập = %d %s; muốn 503", call.method, call.path, res.Status, res.Body)
		}
		if strings.Contains(res.Body, "connection refused") {
			t.Errorf("%s %s: lỗi Redis gốc lộ ra client: %s", call.method, call.path, res.Body)
		}
		if !strings.Contains(logs.String(), `"level":"ERROR"`) || !strings.Contains(logs.String(), "connection refused") {
			t.Errorf("%s %s: log phải ở mức ERROR và có lỗi Redis gốc: %s", call.method, call.path, logs.String())
		}
	}
}

// requireCitizen đã đọc công dân để kiểm khóa / xóa: /api/me dùng lại bản đó, không query lần hai.
func TestCitizenAuthAPI_MeQueriesCitizenOnce(t *testing.T) {
	s := newAuthServer(t, nil)
	token, _ := s.registerAndLogin(t)
	var queries atomic.Int32
	if err := s.db.Callback().Query().After("gorm:query").Register("test:count_queries", func(*gorm.DB) { queries.Add(1) }); err != nil {
		t.Fatal(err)
	}
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/me", testutil.WithBearer(token)); res.Status != http.StatusOK {
		t.Fatalf("GET /api/me = %d %s", res.Status, res.Body)
	}
	if n := queries.Load(); n != 1 {
		t.Errorf("GET /api/me chạy %d query, muốn 1", n)
	}
}

// Tài khoản bị khóa vẫn tự đăng xuất được: nếu không, mở khóa xong token cũ lại dùng được.
func TestCitizenAuthAPI_LockedCitizenCanLogout(t *testing.T) {
	s := newAuthServer(t, nil)
	token, id := s.registerAndLogin(t)
	s.db.Model(&models.Citizen{}).Where("id = ?", id).Update("status", models.AccountLocked)

	if res := testutil.Do(t, s.e, http.MethodPost, "/api/auth/logout", testutil.WithBearer(token)); res.Status != http.StatusNoContent {
		t.Fatalf("tài khoản bị khóa đăng xuất: %d %s; muốn 204", res.Status, res.Body)
	}
	s.db.Model(&models.Citizen{}).Where("id = ?", id).Update("status", models.AccountActive)
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/me", testutil.WithBearer(token)); res.Status != http.StatusUnauthorized {
		t.Errorf("mở khóa rồi dùng token đã đăng xuất: GET /api/me = %d; muốn 401", res.Status)
	}
}
