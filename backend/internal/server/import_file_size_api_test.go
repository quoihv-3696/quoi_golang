package server_test

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// Tệp vượt MaxImportBytes đúng 1 byte nhưng cả body còn nằm trong giới hạn của route: middleware cho qua, handler từ
// chối 413 (khác TestImportAPI_TooLargeBody, nơi cả body vượt giới hạn và bị middleware chặn). Không ghi gì.
func TestImportAPI_FileOneByteOverLimitIsRejectedByHandler(t *testing.T) {
	a := newImportAPI(t)
	var before int64
	a.db.Model(&models.Department{}).Count(&before)
	res := a.post(t, dto.EntityDepartments, bytes.Repeat([]byte("a"), dto.MaxImportBytes+1))
	if res.Status != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d %.100s; muốn 413", res.Status, res.Body)
	}
	if body := importErrorBody(t, res); body["code"] != "payload_too_large" || body["message"] != "Tệp tối đa 5MB" {
		t.Errorf("error = %v; muốn payload_too_large và thông báo của handler", body)
	}
	var after int64
	a.db.Model(&models.Department{}).Count(&after)
	if after != before {
		t.Errorf("phòng ban %d → %d; muốn không đổi", before, after)
	}
}
