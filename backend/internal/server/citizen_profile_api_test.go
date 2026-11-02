package server_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// profileBody là body PUT /api/me/profile hợp lệ của công dân mẫu (registerBody); extra thêm trường JSON (vd. CCCD).
func profileBody(fullName, updatedAt, extra string) string {
	return fmt.Sprintf(`{"full_name":%q,"date_of_birth":"1990-05-20","gender":"female","permanent_address":"Hà Nội",
		"address":"Số 2","phone":"0912345678","email":"an.moi@example.com","updated_at":%q%s}`, fullName, updatedAt, extra)
}

// Luồng demo qua Swagger: xem hồ sơ → sửa với updated_at vừa đọc → đổi CCCD / gửi lại updated_at cũ bị từ chối.
func TestCitizenProfileAPI_GetAndUpdateOwnProfile(t *testing.T) {
	s := newAuthServer(t, nil)
	token, id := s.registerAndLogin(t)
	service := testutil.ServiceType(t, s.db, "KS", testutil.Department(t, s.db, "TP").ID)
	app := testutil.Application(t, s.db, service, nil, false)
	s.db.Model(app).Update("citizen_id", id)

	res := testutil.Do(t, s.e, http.MethodGet, "/api/me/profile", testutil.WithCookie(auth.CitizenCookie, token))
	if res.Status != http.StatusOK || res.JSON["citizen_id_number"] != "001090000123" || res.JSON["applications_count"] != float64(1) {
		t.Fatalf("xem hồ sơ: %d %s", res.Status, res.Body)
	}
	recent := res.JSON["recent_applications"].([]any)
	if first := recent[0].(map[string]any); len(recent) != 1 || first["code"] != app.Code ||
		first["service_name"] != service.Name || first["status"] != "received" || first["status_name"] != "Đã tiếp nhận" {
		t.Errorf("hồ sơ gần đây: %v", recent)
	}
	readAt := res.JSON["updated_at"].(string)

	res = testutil.Do(t, s.e, http.MethodPut, "/api/me/profile", testutil.WithBearer(token),
		testutil.WithJSON(profileBody("Nguyễn Thị An", readAt, `,"citizen_id_number":"001090000123"`)))
	if res.Status != http.StatusOK || res.JSON["full_name"] != "Nguyễn Thị An" || res.JSON["email"] != "an.moi@example.com" ||
		res.JSON["gender"] != "female" || res.JSON["updated_at"] == readAt || res.JSON["applications_count"] != float64(1) {
		t.Fatalf("sửa hồ sơ: %d %s", res.Status, res.Body)
	}

	// SĐT của người khác → 409 conflict chỉ ra ô phone.
	other := models.Citizen{CitizenIDNumber: "001090000456", PasswordHash: "x", FullName: "Trần Bình", DateOfBirth: time.Date(1991, 3, 4, 0, 0, 0, 0, time.UTC),
		Gender: models.GenderMale, PermanentAddress: "Hà Nội", Phone: "0987654321", Email: "binh@example.com",
		Status: models.AccountActive}
	if err := s.db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	// Các lần sửa dưới dùng updated_at của bản PUT trả về: trùng SĐT / email phải ra 409 conflict, không phải stale_update.
	savedAt := res.JSON["updated_at"].(string)
	takenPhone := strings.Replace(profileBody("Tên khác", savedAt, ""), "0912345678", "0987 654 321", 1)
	takenEmail := strings.Replace(profileBody("Tên khác", savedAt, ""), "an.moi@example.com", "BINH@example.com", 1)
	// JSON \u0000 thành byte NUL mà PostgreSQL không lưu được: phải là 422 theo ô, không phải 500.
	nulName := strings.Replace(profileBody("Tên khác", savedAt, ""), "Tên khác", `Tên\u0000khác`, 1)

	cases := []struct {
		name, body, code string
		status           int
		field            string
	}{
		{"đổi CCCD", profileBody("Tên khác", savedAt, `,"citizen_id_number":"001090000999"`),
			"validation_failed", http.StatusUnprocessableEntity, "citizen_id_number"},
		{"NUL trong họ tên", nulName, "validation_failed", http.StatusUnprocessableEntity, "full_name"},
		{"updated_at cũ", profileBody("Tên khác", readAt, ""), "stale_update", http.StatusConflict, ""},
		{"thiếu updated_at", `{"full_name":"Tên khác","date_of_birth":"1990-05-20","gender":"male","permanent_address":"Hà Nội",
			"phone":"0912345678","email":"an@example.com"}`, "validation_failed", http.StatusUnprocessableEntity, "updated_at"},
		{"JSON hỏng", `{"full_name":`, "bad_request", http.StatusBadRequest, ""},
		{"trùng SĐT", takenPhone, "conflict", http.StatusConflict, "phone"},
		{"trùng email", takenEmail, "conflict", http.StatusConflict, "email"},
	}
	for _, tc := range cases {
		res := testutil.Do(t, s.e, http.MethodPut, "/api/me/profile", testutil.WithBearer(token), testutil.WithJSON(tc.body))
		if res.Status != tc.status || errorCode(res) != tc.code {
			t.Errorf("%s: %d %s; muốn %d %s", tc.name, res.Status, res.Body, tc.status, tc.code)
			continue
		}
		if tc.field != "" {
			if fields, _ := res.JSON["error"].(map[string]any)["fields"].(map[string]any); fields[tc.field] == nil {
				t.Errorf("%s: thiếu lỗi ô %s: %s", tc.name, tc.field, res.Body)
			}
		}
	}
	var got models.Citizen
	s.db.First(&got, id)
	if got.FullName != "Nguyễn Thị An" || got.CitizenIDNumber != "001090000123" {
		t.Errorf("chỉ lần sửa hợp lệ được lưu: %+v", got)
	}
}

// Chỉ công dân đang hoạt động, đã đổi mật khẩu mới dùng được /api/me/profile.
func TestCitizenProfileAPI_RejectsOtherSessions(t *testing.T) {
	s := newAuthServer(t, nil)
	token, id := s.registerAndLogin(t)
	createStaff(t, s.db, "canbo@dvc.local", models.RoleSuperAdmin, nil)
	staffToken := s.staffToken(t, "canbo@dvc.local")
	body := testutil.WithJSON(profileBody("Tên khác", "2026-01-01T00:00:00Z", ""))

	check := func(name string, status int, code string, opts ...testutil.Option) {
		t.Helper()
		for _, method := range []string{http.MethodGet, http.MethodPut} {
			res := testutil.Do(t, s.e, method, "/api/me/profile", append(opts, body)...)
			if res.Status != status || errorCode(res) != code {
				t.Errorf("%s %s: %d %s; muốn %d %s", name, method, res.Status, res.Body, status, code)
			}
		}
	}
	check("chưa đăng nhập", http.StatusUnauthorized, "unauthorized")
	check("token cán bộ", http.StatusUnauthorized, "unauthorized", testutil.WithBearer(staffToken))

	s.db.Model(&models.Citizen{ID: id}).Update("must_change_password", true)
	check("phải đổi mật khẩu", http.StatusForbidden, "password_change_required", testutil.WithBearer(token))

	s.db.Model(&models.Citizen{ID: id}).Updates(map[string]any{"must_change_password": false, "status": models.AccountLocked})
	check("bị khóa", http.StatusForbidden, "account_locked", testutil.WithBearer(token))
}
