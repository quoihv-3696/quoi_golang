package server_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/server"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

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
