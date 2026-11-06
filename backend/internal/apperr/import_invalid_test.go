package apperr_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Response không có rows thì JSON không được có key rows (giữ nguyên byte của mọi lỗi cũ).
func TestHandler_RowsKeyOnlyForImportInvalid(t *testing.T) {
	for _, err := range []error{apperr.NotFound("x"), apperr.Validation(map[string]string{"a": "b"}), apperr.Conflict("c")} {
		res := testutil.Do(t, newEcho(func(*echo.Context) error { return err }), http.MethodGet, "/x")
		if _, has := errorBody(t, res)["rows"]; has || strings.Contains(res.Body, `"rows"`) {
			t.Errorf("lỗi %v không được có rows: %s", err, res.Body)
		}
	}
}

func TestHandler_ImportInvalidIncludesRows(t *testing.T) {
	rows := []apperr.RowError{{Row: 2, Column: "email", Message: "Email không hợp lệ"}, {Row: 5, Message: "Trùng dòng 2"}}
	cases := []struct {
		name  string
		total int
		want  string
	}{
		{"đủ lỗi", 2, "File có 2 lỗi"},
		{"bị cắt", 150, "File có 150 lỗi, hiện 2 lỗi đầu"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := testutil.Do(t, newEcho(func(*echo.Context) error { return apperr.ImportInvalid(tc.total, rows) }), http.MethodGet, "/x")
			body := errorBody(t, res)
			got, _ := body["rows"].([]any)
			if res.Status != http.StatusUnprocessableEntity || body["code"] != apperr.CodeImportInvalid || body["message"] != tc.want || len(got) != 2 {
				t.Fatalf("status %d, body %s; muốn 422 import_invalid %q kèm 2 rows", res.Status, res.Body, tc.want)
			}
			first, _ := got[0].(map[string]any)
			if first["row"] != float64(2) || first["column"] != "email" || first["message"] != "Email không hợp lệ" {
				t.Errorf("rows[0] = %v", first)
			}
		})
	}
}
