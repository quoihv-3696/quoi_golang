package csvio_test

import (
	"bytes"
	"encoding/csv"
	"errors"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/csvio"
)

func newTestWriter(t *testing.T, cols ...csvio.Column) (*csvio.Writer, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	w, err := csvio.NewWriter(&buf, cols)
	if err != nil {
		t.Fatal(err)
	}
	return w, &buf
}

func TestWriter_BOMAndHeader(t *testing.T) {
	w, buf := newTestWriter(t, csvio.Column{Name: "a"}, csvio.Column{Name: "b"})
	w.Flush()
	if got, want := buf.String(), csvio.BOM+"a,b\n"; got != want {
		t.Errorf("= %q; muốn %q", got, want)
	}
}

func TestWriter_QuotingCommaQuoteNewline(t *testing.T) {
	w, buf := newTestWriter(t, csvio.Column{Name: "a"}, csvio.Column{Name: "b"}, csvio.Column{Name: "c"})
	if err := w.Write([]string{"x,y", `nói "có"`, "dòng 1\ndòng 2"}); err != nil {
		t.Fatal(err)
	}
	w.Flush()
	want := csvio.BOM + "a,b,c\n" + `"x,y","nói ""có""","dòng 1` + "\n" + `dòng 2"` + "\n"
	if buf.String() != want {
		t.Errorf("= %q; muốn %q", buf.String(), want)
	}
}

func TestWriter_InjectionAndExcelText(t *testing.T) {
	w, buf := newTestWriter(t, csvio.Column{Name: "n"}, csvio.Column{Name: "id", Text: true})
	rows := [][]string{{"=cmd", "012345678901"}, {"Nguyễn", "0901"}, {"+84", "abc123"}, {"x", ""}, {"@a", "-5"}}
	for _, r := range rows {
		if err := w.Write(r); err != nil {
			t.Fatal(err)
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		t.Fatal(err)
	}
	got := strings.TrimPrefix(buf.String(), csvio.BOM)
	// Cột Text: toàn chữ số thì bọc; có chữ, rỗng, hoặc đã bị sanitize ('-5) thì giữ nguyên.
	// Dấu " trong ô được CSV nhân đôi; người đọc (Excel, encoding/csv) thấy đúng ="…".
	want := "n,id\n'=cmd,\"=\"\"012345678901\"\"\"\nNguyễn,\"=\"\"0901\"\"\"\n'+84,abc123\nx,\n'@a,'-5\n"
	if got != want {
		t.Errorf("= %q; muốn %q", got, want)
	}
	recs, err := csv.NewReader(strings.NewReader(got)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if recs[1][1] != `="012345678901"` || recs[2][1] != `="0901"` || recs[1][0] != "'=cmd" {
		t.Errorf("đọc lại: %q", recs)
	}
}

func TestWriter_RejectsWrongRowWidth(t *testing.T) {
	w, _ := newTestWriter(t, csvio.Column{Name: "a"})
	if err := w.Write([]string{"1", "2"}); err == nil {
		t.Error("muốn lỗi khi số ô khác số cột")
	}
}

type failWriter struct{ after int }

var errBroken = errors.New("đứt kết nối")

func (f *failWriter) Write(p []byte) (int, error) {
	if f.after <= 0 {
		return 0, errBroken
	}
	f.after -= len(p)
	return len(p), nil
}

func TestWriter_ReportsUnderlyingWriteError(t *testing.T) {
	w, err := csvio.NewWriter(&failWriter{}, []csvio.Column{{Name: "a"}})
	if err != nil {
		t.Fatal(err)
	}
	if w.Error() != nil {
		t.Errorf("chưa Flush thì chưa có lỗi: %v", w.Error())
	}
	w.Flush()
	if !errors.Is(w.Error(), errBroken) {
		t.Errorf("Error() = %v; muốn %v", w.Error(), errBroken)
	}
}

func TestWriter_WritesNothingBeforeFlush(t *testing.T) {
	w, buf := newTestWriter(t, csvio.Column{Name: "a"})
	if err := w.Write([]string{"x"}); err != nil {
		t.Fatal(err)
	}
	if buf.Len() != 0 {
		t.Errorf("trước Flush w đã nhận %q", buf.String())
	}
	w.Flush()
	if buf.String() != csvio.BOM+"a\nx\n" {
		t.Errorf("sau Flush: %q", buf.String())
	}
}
