package server_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/server"
	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

const adminAppsPath = "/api/admin/applications"

// adminAppAPI là server có kho tệp thật cộng tổ chức mẫu (phòng A: quản lý + 2 cán bộ, phòng B: 1 cán bộ, super admin).
type adminAppAPI struct {
	authServer
	*testutil.AdminScope
	files  storage.Storage
	tokens map[uint]string
}

func newAdminAppAPI(t *testing.T) adminAppAPI {
	t.Helper()
	return newAdminAppAPIWith(t)
}

// newAdminAppAPIWith như newAdminAppAPI, thêm các tùy chọn Deps (vd. withRateLimiter).
func newAdminAppAPIWith(t *testing.T, opts ...func(*server.Deps)) adminAppAPI {
	t.Helper()
	var files storage.Storage
	s := newAuthServer(t, nil, append([]func(*server.Deps){func(d *server.Deps) {
		local, err := storage.NewLocal(t.TempDir(), 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		files, d.Storage = local, local
	}}, opts...)...)
	f := testutil.NewAdminScope(t, s.db)
	hash, err := auth.HashPassword(staffPassword)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.db.Model(&models.StaffAccount{}).Where("1 = 1").Update("password_hash", hash).Error; err != nil {
		t.Fatal(err)
	}
	return adminAppAPI{authServer: s, AdminScope: f, files: files, tokens: map[uint]string{}}
}

func (a adminAppAPI) token(t *testing.T, who *models.StaffAccount) string {
	t.Helper()
	if tok, ok := a.tokens[who.ID]; ok {
		return tok
	}
	a.tokens[who.ID] = a.staffToken(t, who.Email)
	return a.tokens[who.ID]
}

func (a adminAppAPI) do(t *testing.T, method string, who *models.StaffAccount, path string) testutil.Response {
	t.Helper()
	return testutil.Do(t, a.e, method, path, testutil.WithBearer(a.token(t, who)))
}

func (a adminAppAPI) get(t *testing.T, who *models.StaffAccount, path string) testutil.Response {
	t.Helper()
	return a.do(t, http.MethodGet, who, path)
}

// codes là mã hồ sơ của data trong response danh sách, theo thứ tự trả về.
func codes(t *testing.T, res testutil.Response) []string {
	t.Helper()
	if res.Status != http.StatusOK {
		t.Fatalf("list: %d %s", res.Status, res.Body)
	}
	var out []string
	for _, row := range res.JSON["data"].([]any) {
		out = append(out, row.(map[string]any)["code"].(string))
	}
	return out
}

func codesOf(apps ...*models.Application) []string {
	out := make([]string, len(apps))
	for i, a := range apps {
		out[i] = a.Code
	}
	return out
}

func sameStrings(got, want []string) bool { return strings.Join(got, ",") == strings.Join(want, ",") }

// addDocument lưu tệp thật vào kho và gắn vào hồ sơ; trả id tài liệu.
func (a adminAppAPI) addDocument(t *testing.T, app *models.Application, name, content string) uint {
	t.Helper()
	stored, err := a.files.Save(context.Background(), name, strings.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	doc := &models.ApplicationDocument{ApplicationID: app.ID, Kind: models.DocumentSubmission, FileName: stored.FileName,
		StoragePath: stored.Path, MimeType: stored.MimeType, SizeBytes: stored.Size}
	if err := a.db.Create(doc).Error; err != nil {
		t.Fatal(err)
	}
	return doc.ID
}
