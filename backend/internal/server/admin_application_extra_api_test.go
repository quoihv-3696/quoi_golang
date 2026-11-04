package server_test

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Tệp của tài liệu mất khỏi kho: 404, body chỉ là lỗi chung, không lộ nội dung hay đường dẫn lưu trữ.
func TestAdminApplicationAPI_DocumentFileMissingIs404(t *testing.T) {
	a := newAdminAppAPI(t)
	id := a.addDocument(t, a.A1, "to-khai.pdf", "%PDF-1.4 bi-mat")
	var doc models.ApplicationDocument
	if err := a.db.First(&doc, id).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.files.Delete(doc.StoragePath); err != nil {
		t.Fatal(err)
	}
	res := a.get(t, a.StaffA1, adminAppsPath+"/"+itoa(a.A1.ID)+"/documents/"+itoa(id))
	if res.Status != http.StatusNotFound || strings.Contains(res.Body, "bi-mat") || strings.Contains(res.Body, doc.StoragePath) ||
		res.Header.Get("Content-Disposition") != "" {
		t.Errorf("tệp mất: %d %s %v", res.Status, res.Body, res.Header)
	}
}

// Super admin xóa mềm hồ sơ đã trả: thông báo của hồ sơ đó biến mất khỏi danh sách và số chưa đọc của công dân, thông
// báo khác còn nguyên.
func TestAdminApplicationAPI_DeleteHidesCitizenNotifications(t *testing.T) {
	a := newAdminAppAPI(t)
	citizenToken, citizenID := a.registerAndLogin(t)
	testutil.RequireOK(t, a.db.Model(a.Returned).Update("citizen_id", citizenID))
	for _, appID := range []*uint{&a.Returned.ID, &a.A1.ID, nil} {
		testutil.RequireOK(t, a.db.Create(&models.Notification{CitizenID: citizenID, ApplicationID: appID, Type: models.NotificationReceived,
			Title: "tb", Body: "b"}))
	}
	list := func() (int, float64) {
		res := testutil.Do(t, a.e, http.MethodGet, "/api/me/notifications", testutil.WithBearer(citizenToken))
		if res.Status != http.StatusOK {
			t.Fatalf("notifications: %d %s", res.Status, res.Body)
		}
		return len(res.JSON["data"].([]any)), res.JSON["unread_count"].(float64)
	}
	if n, unread := list(); n != 3 || unread != 3 {
		t.Fatalf("trước khi xóa: %d dòng, %v chưa đọc", n, unread)
	}
	if res := a.do(t, http.MethodDelete, a.Super, adminAppsPath+"/"+itoa(a.Returned.ID)); res.Status != http.StatusNoContent {
		t.Fatalf("xóa: %d %s", res.Status, res.Body)
	}
	if n, unread := list(); n != 2 || unread != 2 {
		t.Errorf("sau khi xóa: %d dòng, %v chưa đọc; muốn 2 và 2", n, unread)
	}
	var kept int64
	testutil.RequireOK(t, a.db.Model(&models.Notification{}).Where("application_id = ?", a.Returned.ID).Count(&kept))
	if kept != 1 {
		t.Errorf("dòng thông báo trong DB = %d, muốn 1", kept)
	}
}

// Bộ lọc dịch vụ của danh sách hồ sơ: staff cũng gọi được (API quản lý dịch vụ thì không), gồm dịch vụ đang tắt và đã
// xóa mềm; chưa xóa trước rồi theo tên.
func TestAdminApplicationAPI_ServiceOptionsForEveryStaffRole(t *testing.T) {
	a := newAdminAppAPI(t)
	gone := testutil.ServiceType(t, a.db, "AA", a.DeptA.ID) // tên xếp trước SA / SB nhưng đã xóa nên đứng cuối
	testutil.RequireOK(t, a.db.Delete(gone))
	testutil.RequireOK(t, a.db.Model(a.SvcB).Update("is_active", false))

	res := a.get(t, a.StaffA1, adminAppsPath+"/service-options")
	if res.Status != http.StatusOK {
		t.Fatalf("staff: %d %s", res.Status, res.Body)
	}
	var got []string
	for _, row := range res.JSON["data"].([]any) {
		o := row.(map[string]any)
		got = append(got, o["name"].(string)+"|"+strconv.FormatBool(o["deleted"].(bool)))
	}
	want := []string{a.SvcA.Name + "|false", a.SvcB.Name + "|false", gone.Name + "|true"}
	if !sameStrings(got, want) {
		t.Errorf("options = %v, muốn %v", got, want)
	}
	if res := a.get(t, a.StaffA1, "/api/admin/service-types"); res.Status != http.StatusForbidden {
		t.Errorf("API quản lý dịch vụ vẫn chỉ cho manager / super admin: %d", res.Status)
	}
}
