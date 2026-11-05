package csvio_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/csvio"
)

var cols = []string{"code", "name"}

func read(t *testing.T, content string, maxRows int) ([]csvio.Row, error) {
	t.Helper()
	return csvio.Read(strings.NewReader(content), cols, maxRows)
}

func wantFileError(t *testing.T, err error, contains string) {
	t.Helper()
	var fe *csvio.FileError
	if !errors.As(err, &fe) || !strings.Contains(fe.Message, contains) {
		t.Fatalf("err = %v; muốn lỗi file chứa %q", err, contains)
	}
}

func TestRead_BOMAndComma(t *testing.T) {
	rows, err := read(t, csvio.BOM+"code,name\nA,Phòng A\nB,Phòng B\n", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Cells["code"] != "A" || rows[1].Cells["name"] != "Phòng B" {
		t.Fatalf("rows = %+v", rows)
	}
	if rows[0].Line != 2 || rows[1].Line != 3 {
		t.Errorf("số dòng = %d, %d; muốn 2, 3", rows[0].Line, rows[1].Line)
	}
}

func TestRead_SemicolonDelimiterFromHeader(t *testing.T) {
	rows, err := read(t, "code;name\nA;\"Tên, có dấu phẩy\"\n", 10)
	if err != nil {
		t.Fatal(err)
	}
	if rows[0].Cells["name"] != "Tên, có dấu phẩy" {
		t.Errorf("name = %q", rows[0].Cells["name"])
	}
}

func TestRead_HeaderRules(t *testing.T) {
	t.Run("thiếu cột", func(t *testing.T) {
		_, err := read(t, "code\nA\n", 10)
		wantFileError(t, err, "thiếu cột: name")
	})
	t.Run("trùng cột", func(t *testing.T) {
		_, err := read(t, "code,name,CODE\nA,B,C\n", 10)
		wantFileError(t, err, "trùng cột")
	})
	t.Run("cột lạ trùng tên bỏ qua, không báo lỗi", func(t *testing.T) {
		rows, err := read(t, "code,note,name,NOTE\nA,x,B,y\n", 10)
		if err != nil {
			t.Fatal(err)
		}
		if rows[0].Cells["code"] != "A" || rows[0].Cells["name"] != "B" || len(rows[0].Cells) != 2 {
			t.Errorf("cells = %v", rows[0].Cells)
		}
	})
	t.Run("cột lạ trùng không che lỗi thiếu cột bắt buộc", func(t *testing.T) {
		_, err := read(t, "code,note,NOTE\nA,x,y\n", 10)
		wantFileError(t, err, "thiếu cột: name")
	})
	t.Run("cột lạ bỏ qua, header trim và chữ thường", func(t *testing.T) {
		rows, err := read(t, " Code , NAME ,status,created_at\nA,B,active,2026-01-01\n", 10)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := rows[0].Cells["status"]; ok || rows[0].Cells["code"] != "A" || rows[0].Cells["name"] != "B" {
			t.Errorf("cells = %v", rows[0].Cells)
		}
	})
}

func TestRead_CellCleaning(t *testing.T) {
	rows, err := read(t, "code,name\n\"=\"\"0123456789\"\"\",'=1+1\n'abc,  khoảng trắng  \n", 10)
	if err != nil {
		t.Fatal(err)
	}
	if rows[0].Cells["code"] != "0123456789" || rows[0].Cells["name"] != "=1+1" {
		t.Errorf("dòng 2 = %v", rows[0].Cells)
	}
	if rows[1].Cells["code"] != "'abc" || rows[1].Cells["name"] != "khoảng trắng" {
		t.Errorf("dòng 3 = %v", rows[1].Cells)
	}
}

func TestRead_LineNumbersWithMultilineCellsAndBlankRows(t *testing.T) {
	content := "code,name\nA,\"hai\ndòng\"\n\n,\nB,x\n"
	rows, err := read(t, content, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("len = %d; muốn 2 (bỏ dòng trống)", len(rows))
	}
	if rows[0].Line != 2 || rows[1].Line != 6 {
		t.Errorf("dòng = %d, %d; muốn 2 và 6", rows[0].Line, rows[1].Line)
	}
}

func TestRead_ShortRowGivesEmptyCells(t *testing.T) {
	rows, err := read(t, "code,name\nA\n", 10)
	if err != nil {
		t.Fatal(err)
	}
	if rows[0].Cells["name"] != "" {
		t.Errorf("name = %q", rows[0].Cells["name"])
	}
}

func TestRead_RowLimit(t *testing.T) {
	var b strings.Builder
	b.WriteString("code,name\n")
	for i := range 4 {
		fmt.Fprintf(&b, "A%d,n\n", i)
	}
	if _, err := read(t, b.String(), 4); err != nil {
		t.Fatalf("đúng giới hạn phải qua: %v", err)
	}
	_, err := read(t, b.String(), 3)
	wantFileError(t, err, "vượt quá 3 dòng")
}

func TestRead_FileErrors(t *testing.T) {
	cases := map[string]struct{ content, want string }{
		"UTF-8 sai":                 {"code,name\nA,\xff\xfe\n", "UTF-8"},
		"file rỗng":                 {"", "File rỗng"},
		"chỉ có header":             {"code,name\n", "không có dòng dữ liệu"},
		"chỉ dòng trống":            {"code,name\n,\n\n", "không có dòng dữ liệu"},
		"ngoặc kép hỏng":            {"code,name\nA,\"chưa đóng\nB,x\n", "Dòng 2"},
		"ngoặc kép giữa ô":          {"code,name\nA,ab\"c\n", "Dòng 2"},
		"ngoặc kép hỏng ở header":   {"code,\"name\nA,B\n", "Dòng 1"},
		"ngoặc kép giữa ô ở header": {"co\"de,name\nA,B\n", "Dòng 1"},
		// NUL hợp lệ với UTF-8 nhưng Postgres từ chối: phải dừng ở đây, không xuống tới truy vấn tra mã (500).
		"ký tự NUL":        {"code,name\nA,B\nA\x00,x\n", "Dòng 3 chứa ký tự NUL"},
		"UTF-16 không BOM": {"c\x00o\x00d\x00e\x00\n\x00", "Dòng 1 chứa ký tự NUL"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := read(t, tc.content, 10)
			wantFileError(t, err, tc.want)
		})
	}
}
