package server_test

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/formschema"
	"github.com/awesome-academy/quoi_golang/backend/internal/mailer"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/server"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

const submitPath = "/api/applications"

// submitAPI: server có storage trên thư mục tạm, FakeMailer, công dân đã đăng nhập và dịch vụ có form "họ tên + 2 trường file".
type submitAPI struct {
	authServer
	token   string
	citizen uint
	service *models.ServiceType
	dir     string
	mail    *mailer.FakeMailer
	emails  *services.NotificationEmailer
}

func newSubmitAPI(t *testing.T, maxFileBytes int64) submitAPI {
	t.Helper()
	dir := t.TempDir()
	fake := &mailer.FakeMailer{}
	var emails *services.NotificationEmailer
	s := newAuthServer(t, nil, func(d *server.Deps) {
		files, err := storage.NewLocal(dir, maxFileBytes)
		if err != nil {
			t.Fatal(err)
		}
		d.MaxUploadBytes = maxFileBytes
		d.Storage = files
		emails = services.NewNotificationEmailer(fake, repository.NewApplicationSubmissionRepository(d.DB))
		d.Emails = emails
	})
	token, id := s.registerAndLogin(t)
	service := testutil.ServiceType(t, s.db, "KS", testutil.Department(t, s.db, "TP").ID)
	fields := formschema.Normalize([]formschema.Field{
		{Key: "full_name", Label: "Họ tên", Type: formschema.TypeText, Required: true},
		{Key: "ct01", Label: "Tờ khai", Type: formschema.TypeFile, Required: true},
		{Key: "proof", Label: "Giấy tờ", Type: formschema.TypeFile, Multiple: true},
	})
	if err := s.db.Model(service).Update("form_fields", models.MustJSON(fields)).Error; err != nil {
		t.Fatal(err)
	}
	return submitAPI{authServer: s, token: token, citizen: id, service: service, dir: dir, mail: fake, emails: emails}
}

func (a submitAPI) values(formData string) map[string]string {
	return map[string]string{"service_type_id": itoa(a.service.ID), "form_data": formData}
}

func itoa(n uint) string { return strconv.FormatUint(uint64(n), 10) }

func (a submitAPI) post(t *testing.T, values map[string]string, files ...testutil.MultipartFile) testutil.Response {
	t.Helper()
	return testutil.Do(t, a.e, http.MethodPost, submitPath, testutil.WithBearer(a.token), testutil.WithMultipart(t, values, files...))
}

func (a submitAPI) storedFiles(t *testing.T) int {
	t.Helper()
	n := 0
	if err := filepath.WalkDir(a.dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return n
}

func (a submitAPI) applications(t *testing.T) int64 {
	t.Helper()
	var n int64
	a.db.Model(&models.Application{}).Count(&n)
	return n
}

func twoFiles() []testutil.MultipartFile {
	return []testutil.MultipartFile{
		{Field: "file_1", FileName: "to-khai.pdf", Content: testutil.PDF(300)},
		{Field: "file_2", FileName: "anh.png", Content: testutil.PNG(300)},
	}
}

const apiFormData = `{"full_name":"Nguyễn Văn An","ct01":"file_1","proof":["file_2"]}`

// Luồng demo qua Swagger: nộp 2 tệp → 201 kèm mã hồ sơ, tệp đã lưu, email xác nhận gửi tới email tài khoản.
func TestApplicationSubmitAPI_SubmitsWithTwoFiles(t *testing.T) {
	a := newSubmitAPI(t, 1<<20)
	res := a.post(t, a.values(apiFormData), twoFiles()...)
	if res.Status != http.StatusCreated {
		t.Fatalf("nộp hồ sơ: %d %s", res.Status, res.Body)
	}
	if code, _ := res.JSON["code"].(string); !strings.HasPrefix(code, "HS-") || res.JSON["status"] != "received" ||
		res.JSON["status_name"] != "Đã tiếp nhận" || res.JSON["id"] == nil || res.JSON["submitted_at"] == nil {
		t.Errorf("body = %s", res.Body)
	}
	var app models.Application
	if err := a.db.First(&app).Error; err != nil || app.CitizenID != a.citizen || app.Code != res.JSON["code"] {
		t.Errorf("hồ sơ = %+v, %v", app, err)
	}
	if n := a.storedFiles(t); n != 2 {
		t.Errorf("có %d tệp trên đĩa, muốn 2", n)
	}
	a.emails.Wait()
	sent := a.mail.Sent()
	if len(sent) != 1 || sent[0].To[0] != "an@example.com" || !strings.Contains(sent[0].Subject, app.Code) {
		t.Errorf("email = %+v", sent)
	}
}

func TestApplicationSubmitAPI_RejectsInvalidSubmissions(t *testing.T) {
	a := newSubmitAPI(t, 1024)
	pdf := func(field string) testutil.MultipartFile {
		return testutil.MultipartFile{Field: field, FileName: field + ".pdf", Content: testutil.PDF(100)}
	}
	withID := func(id string) map[string]string {
		v := a.values(apiFormData)
		v["service_type_id"] = id
		return v
	}
	// file_1..file_{Max+1}: tính theo hằng để test vẫn đúng khi đổi số tệp tối đa.
	tooManyParts := []testutil.MultipartFile{}
	for i := 1; i <= dto.MaxApplicationFiles+1; i++ {
		tooManyParts = append(tooManyParts, pdf("file_"+strconv.Itoa(i)))
	}
	cases := []struct {
		name   string
		values map[string]string
		files  []testutil.MultipartFile
		status int
		field  string
	}{
		{"MIME sai", a.values(apiFormData), []testutil.MultipartFile{pdf("file_1"), {Field: "file_2", FileName: "x.png", Content: []byte("không phải ảnh")}},
			http.StatusUnprocessableEntity, "proof"},
		{"tệp quá MaxUploadBytes", a.values(apiFormData), []testutil.MultipartFile{{Field: "file_1", FileName: "big.pdf", Content: testutil.PDF(2048)}, pdf("file_2")},
			http.StatusRequestEntityTooLarge, ""},
		{"quá số ô tệp tối đa", a.values(apiFormData), tooManyParts, http.StatusUnprocessableEntity, "files"},
		{"ô tệp lạ", a.values(apiFormData), []testutil.MultipartFile{pdf("file_1"), pdf("file_2"), pdf("avatar")}, http.StatusUnprocessableEntity, "files"},
		{"ô tệp file_0", a.values(apiFormData), []testutil.MultipartFile{pdf("file_1"), pdf("file_0")}, http.StatusUnprocessableEntity, "files"},
		{"ô tệp số viết không chuẩn", a.values(apiFormData), []testutil.MultipartFile{pdf("file_1"), pdf("file_02")}, http.StatusUnprocessableEntity, "files"},
		{"ô tệp số có dấu", a.values(apiFormData), []testutil.MultipartFile{pdf("file_1"), pdf("file_+2")}, http.StatusUnprocessableEntity, "files"},
		{"hai tệp trong một ô", a.values(apiFormData), []testutil.MultipartFile{pdf("file_1"), pdf("file_2"), pdf("file_2")}, http.StatusUnprocessableEntity, "files"},
		{"ô tệp không trường nào dùng", a.values(apiFormData), []testutil.MultipartFile{pdf("file_1"), pdf("file_2"), pdf("file_3")}, http.StatusUnprocessableEntity, "file_3"},
		{"thiếu form_data", map[string]string{"service_type_id": itoa(a.service.ID)}, twoFiles(), http.StatusUnprocessableEntity, "form_data"},
		{"form_data không phải object", a.values(`[1]`), twoFiles(), http.StatusUnprocessableEntity, "form_data"},
		{"thiếu trường bắt buộc", a.values(`{"ct01":"file_1","proof":["file_2"]}`), twoFiles(), http.StatusUnprocessableEntity, "full_name"},
		{"service_type_id không phải số", withID("abc"), twoFiles(), http.StatusUnprocessableEntity, "service_type_id"},
		{"service_type_id bằng 0", withID("0"), twoFiles(), http.StatusUnprocessableEntity, "service_type_id"},
		{"dịch vụ không tồn tại", withID("999999"), twoFiles(), http.StatusNotFound, ""},
	}
	for _, tc := range cases {
		res := a.post(t, tc.values, tc.files...)
		if res.Status != tc.status {
			t.Errorf("%s: %d %s; muốn %d", tc.name, res.Status, res.Body, tc.status)
			continue
		}
		if tc.field != "" {
			fields, _ := res.JSON["error"].(map[string]any)["fields"].(map[string]any)
			if fields[tc.field] == nil {
				t.Errorf("%s: fields = %v, muốn có lỗi ở %s", tc.name, fields, tc.field)
			}
		}
	}
	if n := a.applications(t); n != 0 || a.storedFiles(t) != 0 {
		t.Errorf("còn %d hồ sơ và %d tệp sau các lần nộp lỗi", n, a.storedFiles(t))
	}
}

// Swagger 2.0 không khai báo được tên phần động nên Submit liệt kê sẵn các ô file_N: phải đúng file_1..file_N với N là
// dto.MaxApplicationFiles, đổi hằng mà quên sửa @Param thì test này báo.
func TestApplicationSubmitAPI_SwaggerListsOneFilePartPerAllowedFile(t *testing.T) {
	e := server.New(server.Deps{DB: testutil.DB(t)})
	res := testutil.Do(t, e, http.MethodGet, "/docs/swagger.json")
	var spec struct {
		Paths map[string]map[string]struct {
			Parameters []struct {
				Name string `json:"name"`
				In   string `json:"in"`
				Type string `json:"type"`
			} `json:"parameters"`
		} `json:"paths"`
	}
	if err := json.Unmarshal([]byte(res.Body), &spec); err != nil {
		t.Fatalf("swagger.json: %d %v", res.Status, err)
	}
	var got []string
	for _, p := range spec.Paths["/applications"]["post"].Parameters {
		if p.In == "formData" && p.Type == "file" {
			got = append(got, p.Name)
		}
	}
	var want []string
	for i := 1; i <= dto.MaxApplicationFiles; i++ {
		want = append(want, "file_"+strconv.Itoa(i))
	}
	if !slices.Equal(got, want) {
		t.Errorf("ô tệp trong swagger = %v, muốn %v (dto.MaxApplicationFiles = %d)", got, want, dto.MaxApplicationFiles)
	}
}
