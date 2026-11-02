package models_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

func TestFormatApplicationCode(t *testing.T) {
	at := time.Date(2026, 10, 27, 9, 30, 0, 0, time.UTC)
	if got := models.FormatApplicationCode(at, 123); got != "HS-20261027-000123" {
		t.Errorf("FormatApplicationCode = %q, muốn HS-20261027-000123", got)
	}
}

// Ngày trong mã theo giờ Việt Nam: 18:00 UTC ngày 1/11 đã là 01:00 ngày 2/11 ở Việt Nam.
func TestFormatApplicationCode_UsesVietnamDate(t *testing.T) {
	at := time.Date(2026, 11, 1, 18, 0, 0, 0, time.UTC)
	if got := models.FormatApplicationCode(at, 7); got != "HS-20261102-000007" {
		t.Errorf("FormatApplicationCode = %q, muốn HS-20261102-000007", got)
	}
}

func TestJSON_ValueAndScan(t *testing.T) {
	j := models.MustJSON(map[string]any{"a": 1})
	v, err := j.Value()
	if err != nil || v != `{"a":1}` {
		t.Fatalf("Value = %v, %v; muốn chuỗi JSON", v, err)
	}
	if v, err := models.JSON(nil).Value(); v != nil || err != nil {
		t.Errorf("JSON rỗng Value = %v, %v; muốn nil để cột dùng default", v, err)
	}
	if _, err := models.JSON(`{bad`).Value(); err == nil {
		t.Error("JSON hỏng phải báo lỗi thay vì ghi xuống DB")
	}

	var scanned models.JSON
	for _, src := range []any{[]byte(`[1,2]`), `[1,2]`} {
		if err := scanned.Scan(src); err != nil || string(scanned) != `[1,2]` {
			t.Errorf("Scan(%T) = %s, %v", src, scanned, err)
		}
	}
	if err := scanned.Scan(42); err == nil {
		t.Error("Scan kiểu lạ phải báo lỗi")
	}

	out, err := json.Marshal(struct{ F models.JSON }{F: models.JSON(`{"x":true}`)})
	if err != nil || string(out) != `{"F":{"x":true}}` {
		t.Errorf("Marshal = %s, %v; muốn giữ nguyên JSON thô", out, err)
	}
}

func TestJSON_NilScanUnmarshalAndMustJSONPanic(t *testing.T) {
	j := models.JSON(`{"a":1}`)
	if err := j.Scan(nil); err != nil || j != nil {
		t.Errorf("Scan(nil) = %s, %v; muốn đặt về nil", j, err)
	}
	if out, err := models.JSON(nil).MarshalJSON(); err != nil || string(out) != "null" {
		t.Errorf("MarshalJSON rỗng = %s, %v; muốn null", out, err)
	}

	var doc struct {
		F models.JSON `json:"f"`
	}
	if err := json.Unmarshal([]byte(`{"f":{"b":[1,2]}}`), &doc); err != nil || string(doc.F) != `{"b":[1,2]}` {
		t.Errorf("Unmarshal = %s, %v; muốn giữ nguyên JSON thô", doc.F, err)
	}

	defer func() {
		if recover() == nil {
			t.Error("MustJSON phải panic với giá trị không mã hóa được")
		}
	}()
	models.MustJSON(make(chan int))
}
