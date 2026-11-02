package server_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

const adminCitizenBody = `{"citizen_id_number":"001090000777","password":"mat-khau-tam","full_name":"Lê Thị Hoa",
	"date_of_birth":"1992-03-04","gender":"female","permanent_address":"Huế","phone":"0900000777","email":"hoa@example.com"}`

func TestCitizenAdminAPI_SuperAdminFlow(t *testing.T) {
	s := newAuthServer(t, nil)
	createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	admin := testutil.WithBearer(s.staffToken(t, "admin@dvc.local"))
	do := func(method, path, body string) testutil.Response {
		return testutil.Do(t, s.e, method, path, admin, testutil.WithJSON(body))
	}

	created := do(http.MethodPost, "/api/admin/citizens", adminCitizenBody)
	if created.Status != http.StatusCreated || created.JSON["must_change_password"] != true || created.JSON["updated_at"] == nil {
		t.Fatalf("tạo: %d %s", created.Status, created.Body)
	}
	if _, leaked := created.JSON["password_hash"]; leaked {
		t.Fatal("response lộ password_hash")
	}
	id := uint(created.JSON["id"].(float64))
	base := fmt.Sprintf("/api/admin/citizens/%d", id)

	dup := do(http.MethodPost, "/api/admin/citizens", adminCitizenBody)
	fields, _ := dup.JSON["error"].(map[string]any)["fields"].(map[string]any)
	if dup.Status != http.StatusConflict || len(fields) != 3 {
		t.Errorf("trùng cả ba: %d %s", dup.Status, dup.Body)
	}
	if res := do(http.MethodPost, "/api/admin/citizens", `{"citizen_id_number":"1"}`); res.Status != http.StatusUnprocessableEntity {
		t.Errorf("thiếu dữ liệu: %d; muốn 422", res.Status)
	}

	// Công dân tạo hộ đăng nhập được và bị bắt đổi mật khẩu.
	login := func(password string) testutil.Response {
		return testutil.Do(t, s.e, http.MethodPost, "/api/auth/login",
			testutil.WithJSON(`{"citizen_id_number":"001090000777","password":"`+password+`"}`))
	}
	first := login("mat-khau-tam")
	if first.Status != http.StatusOK || first.JSON["citizen"].(map[string]any)["must_change_password"] != true {
		t.Fatalf("đăng nhập tài khoản tạo hộ: %d %s", first.Status, first.Body)
	}
	oldToken := first.JSON["token"].(string)

	if res := do(http.MethodGet, "/api/admin/citizens?q=hoa&status=active", ""); res.Status != http.StatusOK ||
		len(res.JSON["data"].([]any)) != 1 || res.JSON["meta"].(map[string]any)["total"] != float64(1) {
		t.Errorf("danh sách: %d %s", res.Status, res.Body)
	}
	if res := do(http.MethodGet, "/api/admin/citizens?status=banned&page=0", ""); res.Status != http.StatusUnprocessableEntity {
		t.Errorf("tham số sai: %d; muốn 422", res.Status)
	}
	detail := do(http.MethodGet, base, "")
	if detail.Status != http.StatusOK || detail.JSON["application_count"] != float64(0) || detail.JSON["open_applications"] != float64(0) {
		t.Errorf("chi tiết: %d %s", detail.Status, detail.Body)
	}

	update := fmt.Sprintf(`{"full_name":"Lê Hoa","date_of_birth":"1992-03-04","gender":"female","permanent_address":"Huế",
		"address":null,"phone":"0900000777","email":"hoa@example.com","updated_at":%q}`, detail.JSON["updated_at"])
	if res := do(http.MethodPut, base, update); res.Status != http.StatusOK || res.JSON["full_name"] != "Lê Hoa" {
		t.Fatalf("sửa: %d %s", res.Status, res.Body)
	}
	if res := do(http.MethodPut, base, update); res.Status != http.StatusConflict || errorCode(res) != "stale_update" {
		t.Errorf("sửa bằng updated_at cũ: %d; muốn 409", res.Status)
	}

	// Khóa: đăng nhập và mọi request của người đó là 403 account_locked; mở khóa thì phải đăng nhập lại.
	if res := do(http.MethodPatch, base+"/lock", ""); res.Status != http.StatusNoContent {
		t.Fatalf("khóa: %d %s", res.Status, res.Body)
	}
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/me", testutil.WithBearer(oldToken)); res.Status != http.StatusForbidden || errorCode(res) != "account_locked" {
		t.Errorf("công dân bị khóa gọi /api/me: %d %s; muốn 403 account_locked", res.Status, res.Body)
	}
	if res := login("mat-khau-tam"); res.Status != http.StatusForbidden || errorCode(res) != "account_locked" {
		t.Errorf("đăng nhập khi bị khóa: %d %s; muốn 403 account_locked", res.Status, res.Body)
	}
	if res := do(http.MethodPatch, base+"/unlock", ""); res.Status != http.StatusNoContent {
		t.Fatalf("mở khóa: %d", res.Status)
	}
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/me", testutil.WithBearer(oldToken)); res.Status != http.StatusUnauthorized {
		t.Errorf("token cấp trước lúc khóa, sau mở khóa: %d; muốn 401", res.Status)
	}
	oldToken = login("mat-khau-tam").JSON["token"].(string)

	// Cấp lại mật khẩu: phiên cũ chết (cả cookie), mật khẩu cũ hết dùng, đăng nhập bằng mật khẩu mới bị bắt đổi.
	if res := do(http.MethodPatch, base+"/password", `{"password":"short"}`); res.Status != http.StatusUnprocessableEntity {
		t.Errorf("mật khẩu yếu: %d; muốn 422", res.Status)
	}
	if res := do(http.MethodPatch, base+"/password", `{"password":"mat-khau-moi-1"}`); res.Status != http.StatusNoContent {
		t.Fatalf("cấp lại mật khẩu: %d %s", res.Status, res.Body)
	}
	if res := testutil.Do(t, s.e, http.MethodGet, "/api/me", testutil.WithCookie(auth.CitizenCookie, oldToken)); res.Status != http.StatusUnauthorized {
		t.Errorf("phiên cũ sau cấp lại mật khẩu: %d; muốn 401", res.Status)
	}
	if res := login("mat-khau-tam"); res.Status != http.StatusUnauthorized {
		t.Errorf("mật khẩu cũ: %d; muốn 401", res.Status)
	}
	if res := login("mat-khau-moi-1"); res.Status != http.StatusOK || res.JSON["citizen"].(map[string]any)["must_change_password"] != true {
		t.Errorf("đăng nhập mật khẩu mới: %d %s", res.Status, res.Body)
	}

	if res := do(http.MethodDelete, base, ""); res.Status != http.StatusNoContent {
		t.Fatalf("xóa: %d %s", res.Status, res.Body)
	}
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		if res := do(method, base, ""); res.Status != http.StatusNotFound {
			t.Errorf("%s công dân đã xóa: %d; muốn 404", method, res.Status)
		}
	}
	if res := do(http.MethodGet, "/api/admin/citizens/abc", ""); res.Status != http.StatusNotFound {
		t.Errorf("id sai định dạng: %d; muốn 404", res.Status)
	}
	if res := do(http.MethodPost, "/api/admin/citizens", adminCitizenBody); res.Status != http.StatusCreated {
		t.Errorf("CCCD / email / SĐT của công dân đã xóa dùng lại được: %d %s", res.Status, res.Body)
	}
}

func TestCitizenAdminAPI_DeleteBlockedByOpenApplication(t *testing.T) {
	s := newAuthServer(t, nil)
	createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	admin := testutil.WithBearer(s.staffToken(t, "admin@dvc.local"))
	dept := testutil.Department(t, s.db, "TP")
	app := testutil.Application(t, s.db, testutil.ServiceType(t, s.db, "KS", dept.ID), nil, false)
	path := fmt.Sprintf("/api/admin/citizens/%d", app.CitizenID)

	if res := testutil.Do(t, s.e, http.MethodDelete, path, admin); res.Status != http.StatusConflict || errorCode(res) != "conflict" {
		t.Errorf("xóa công dân còn hồ sơ chưa đóng: %d %s; muốn 409", res.Status, res.Body)
	}
	if res := testutil.Do(t, s.e, http.MethodGet, path, admin); res.JSON["open_applications"] != float64(1) || res.JSON["application_count"] != float64(1) {
		t.Errorf("chi tiết: %s", res.Body)
	}
	s.db.Model(app).Update("returned_at", s.db.NowFunc())
	if res := testutil.Do(t, s.e, http.MethodDelete, path, admin); res.Status != http.StatusNoContent {
		t.Errorf("xóa công dân hết hồ sơ chưa đóng: %d %s; muốn 204", res.Status, res.Body)
	}
	var n int64
	s.db.Model(&models.Application{}).Where("id = ?", app.ID).Count(&n)
	if n != 1 {
		t.Error("hồ sơ phải được giữ lại")
	}
}
