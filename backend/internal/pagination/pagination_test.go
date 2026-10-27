package pagination_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func parseVia(t *testing.T, query string) testutil.Response {
	t.Helper()
	e := echo.New()
	e.HTTPErrorHandler = apperr.Handler
	e.GET("/items", func(c *echo.Context) error {
		p, err := pagination.Parse(c)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]int{"page": p.Page, "size": p.Size, "offset": p.Offset()})
	})
	return testutil.Do(t, e, http.MethodGet, "/items"+query)
}

func TestParse(t *testing.T) {
	cases := []struct {
		query              string
		page, size, offset float64
	}{
		{"", 1, 20, 0},
		{"?page=3&size=10", 3, 10, 20},
		{"?size=100", 1, 100, 0},
		// Trang vượt tổng số trang vẫn hợp lệ: API trả mảng rỗng, không phải 404.
		{"?page=1000&size=100", 1000, 100, 99900},
	}
	for _, tc := range cases {
		res := parseVia(t, tc.query)
		if res.Status != http.StatusOK || res.JSON["page"] != tc.page || res.JSON["size"] != tc.size || res.JSON["offset"] != tc.offset {
			t.Errorf("%q → %d %s; muốn page %v size %v offset %v", tc.query, res.Status, res.Body, tc.page, tc.size, tc.offset)
		}
	}
}

func TestParse_RejectsInvalidValues(t *testing.T) {
	for _, q := range []string{"?page=0", "?page=-1", "?page=abc", "?page=100001", "?page=1000000000000000000", "?size=0", "?size=101", "?size=x", "?page=0&size=500"} {
		res := parseVia(t, q)
		body, _ := res.JSON["error"].(map[string]any)
		if res.Status != http.StatusUnprocessableEntity || body["code"] != apperr.CodeValidation {
			t.Errorf("%q → %d %s; muốn 422 validation_failed", q, res.Status, res.Body)
		}
	}
	res := parseVia(t, "?page=0&size=500")
	fields, _ := res.JSON["error"].(map[string]any)["fields"].(map[string]any)
	if fields["page"] == nil || fields["size"] == nil {
		t.Errorf("phải báo đủ cả page và size: %s", res.Body)
	}
}

func TestApply_AddsLimitAndOffset(t *testing.T) {
	db, err := gorm.Open(postgres.New(postgres.Config{DSN: "host=localhost"}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	type item struct{ ID uint }
	sql := db.ToSQL(func(tx *gorm.DB) *gorm.DB {
		var items []item
		return pagination.Apply(tx.Model(&item{}), pagination.Page{Page: 3, Size: 10}).Find(&items)
	})
	if !strings.Contains(sql, "LIMIT 10") || !strings.Contains(sql, "OFFSET 20") {
		t.Errorf("SQL = %q, muốn LIMIT 10 OFFSET 20", sql)
	}
}

func TestNewList_RendersEmptyArrayAndMeta(t *testing.T) {
	out, err := json.Marshal(pagination.NewList[string](nil, pagination.Page{Page: 2, Size: 5}, 7))
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"data":[],"meta":{"page":2,"size":5,"total":7}}`; string(out) != want {
		t.Errorf("JSON = %s, muốn %s", out, want)
	}
}
