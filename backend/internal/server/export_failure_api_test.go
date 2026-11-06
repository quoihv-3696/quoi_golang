package server_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/awesome-academy/quoi_golang/backend/internal/csvio"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

var errInjected = errors.New("lỗi DB giả lập")

// keysetAfter lấy afterID từ điều kiện "citizens.id > ?" của câu truy vấn (chạy trước khi GORM dựng SQL nên chưa có Vars).
func keysetAfter(tx *gorm.DB) (uint, bool) {
	where, ok := tx.Statement.Clauses["WHERE"].Expression.(clause.Where)
	if !ok {
		return 0, false
	}
	for _, e := range where.Exprs {
		if x, ok := e.(clause.Expr); ok && strings.HasPrefix(x.SQL, "citizens.id >") && len(x.Vars) == 1 {
			after, ok := x.Vars[0].(uint)
			return after, ok
		}
	}
	return 0, false
}

// failCitizenBatches làm truy vấn (Scan đi qua callback Row của GORM) export bảng citizens lỗi: onlyFromAfter = false là lỗi mọi lô (kể cả lô đầu);
// true là chỉ lỗi từ lô có afterID >= minAfterID. Chỉ gắn vào *gorm.DB của test này.
func failCitizenBatches(t *testing.T, db *gorm.DB, minAfterID uint, onlyFromAfter bool) {
	t.Helper()
	err := db.Callback().Row().Before("gorm:row").Register("test:fail_citizen_export", func(tx *gorm.DB) {
		after, ok := keysetAfter(tx)
		if ok && (!onlyFromAfter || after >= minAfterID) {
			_ = tx.AddError(errInjected)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

func superToken(t *testing.T, s authServer) string {
	t.Helper()
	createStaff(t, s.db, "super@dvc.local", models.RoleSuperAdmin, nil)
	return s.staffToken(t, "super@dvc.local")
}

func TestExportAPI_FirstBatchErrorIsJSON500NotADownload(t *testing.T) {
	s := newAuthServer(t, nil)
	token := superToken(t, s)
	failCitizenBatches(t, s.db, 0, false)
	res := testutil.Do(t, s.e, http.MethodGet, exportPath+"citizens.csv", testutil.WithBearer(token))
	if res.Status != http.StatusInternalServerError || !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") ||
		res.Header.Get("Content-Disposition") != "" || strings.HasPrefix(res.Body, csvio.BOM) || res.JSON["error"] == nil {
		t.Errorf("%d %v %q", res.Status, res.Header, res.Body)
	}
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", res.Header.Get("Cache-Control"))
	}
	var logs []models.ActivityLog
	s.db.Where("action = ?", models.ActionCitizenExport).Find(&logs)
	if len(logs) != 1 || logs[0].Description != "Xuất CSV công dân: dừng giữa chừng, đã ghi tối đa 0 dòng" {
		t.Errorf("log: %+v", logs)
	}
}

// Lỗi ở lô sau khi tệp đã commit 200: kết nối bị cắt nên client nhận lỗi, không nhận tệp cụt trông như hợp lệ.
func TestExportAPI_LaterBatchErrorAbortsConnection(t *testing.T) {
	s := newAuthServer(t, nil)
	token := superToken(t, s)
	n := repository.ExportBatchSize + 1
	cs := make([]models.Citizen, n)
	for i := range cs {
		cs[i] = models.Citizen{CitizenIDNumber: fmt.Sprintf("%012d", i+1), PasswordHash: "x", FullName: "Công dân", Gender: models.GenderMale,
			DateOfBirth: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), PermanentAddress: "Hà Nội", Phone: fmt.Sprintf("09%08d", i+1),
			Email: fmt.Sprintf("bulk%d@example.com", i+1), Status: models.AccountActive}
	}
	if err := s.db.CreateInBatches(cs, 200).Error; err != nil {
		t.Fatal(err)
	}
	failCitizenBatches(t, s.db, 1, true)

	srv := httptest.NewServer(s.e)
	defer srv.Close()
	req, err := http.NewRequest(http.MethodGet, srv.URL+exportPath+"citizens.csv", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err == nil {
		t.Fatalf("muốn lỗi khi đọc tệp bị cắt, nhận %d byte hợp lệ", len(body))
	}
	var logs []models.ActivityLog
	s.db.Where("action = ?", models.ActionCitizenExport).Find(&logs)
	want := fmt.Sprintf("Xuất CSV công dân: dừng giữa chừng, đã ghi tối đa %d dòng", repository.ExportBatchSize)
	if len(logs) != 1 || logs[0].Description != want {
		t.Errorf("log: %+v; muốn %q", logs, want)
	}
}
