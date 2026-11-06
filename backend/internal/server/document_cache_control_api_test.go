package server_test

import (
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

const noStore = "private, no-store"

func TestDocumentDownload_CitizenSideIsNoStore(t *testing.T) {
	a := newMyAppAPI(t)
	var doc models.ApplicationDocument
	if err := a.db.Where("application_id = ?", a.id).First(&doc).Error; err != nil {
		t.Fatal(err)
	}
	res := a.get(t, a.token, a.appPath("/documents/"+itoa(doc.ID)))
	if res.Status != http.StatusOK || res.Header.Get("Cache-Control") != noStore {
		t.Errorf("công dân: %d Cache-Control=%q", res.Status, res.Header.Get("Cache-Control"))
	}
}

func TestDocumentDownload_StaffSideIsNoStore(t *testing.T) {
	a := newAdminAppAPI(t)
	id := a.addDocument(t, a.A1, "to-khai.pdf", "%PDF-1.4 noi-dung")
	res := a.get(t, a.StaffA1, adminAppsPath+"/"+itoa(a.A1.ID)+"/documents/"+itoa(id))
	if res.Status != http.StatusOK || res.Header.Get("Cache-Control") != noStore {
		t.Errorf("cán bộ: %d Cache-Control=%q", res.Status, res.Header.Get("Cache-Control"))
	}
}
