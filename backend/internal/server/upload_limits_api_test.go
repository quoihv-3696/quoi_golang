package server_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Route công khai: không gửi token vẫn 200, giá trị lấy từ cấu hình thật.
func TestUploadLimitsAPI_PublicAndReal(t *testing.T) {
	s := newAuthServer(t, nil)
	res := testutil.Do(t, s.e, http.MethodGet, "/api/upload-limits")
	if res.Status != http.StatusOK {
		t.Fatalf("%d %s; muốn 200", res.Status, res.Body)
	}
	var got dto.UploadLimitsResponse
	if err := json.Unmarshal([]byte(res.Body), &got); err != nil {
		t.Fatal(err)
	}
	want := dto.UploadLimitsResponse{MaxFileBytes: 1 << 20, MaxFiles: dto.MaxApplicationFiles, AllowedTypes: storage.AllowedTypes()}
	if got.MaxFileBytes != want.MaxFileBytes || got.MaxFiles != want.MaxFiles || !slices.Equal(got.AllowedTypes, want.AllowedTypes) {
		t.Errorf("upload-limits = %+v, muốn %+v", got, want)
	}
}
