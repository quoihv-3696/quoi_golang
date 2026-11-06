package csvio

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

// FileError là lỗi của cả file import (không phải UTF-8, sai header, rỗng, quá nhiều dòng, CSV hỏng), khác lỗi từng dòng.
type FileError struct{ Message string }

func (e *FileError) Error() string { return e.Message }

func fileErrorf(format string, args ...any) error {
	return &FileError{Message: fmt.Sprintf(format, args...)}
}

// Row là một dòng dữ liệu: Line là số dòng trong file (header là dòng 1), Cells chỉ gồm các cột bắt buộc, mỗi ô đã
// qua UnwrapExcelText → Unsanitize → TrimSpace.
type Row struct {
	Line  int
	Cells map[string]string
}

// Read đọc file import: bỏ BOM, kiểm UTF-8 và không có NUL, nhận dấu phân cách ';' hoặc ',' từ dòng header, kiểm
// header chứa đủ required (so khớp chính xác, chữ thường; không được trùng cột; cột lạ bị bỏ qua) rồi trả các dòng dữ
// liệu, bỏ dòng trống hoàn toàn. Số dòng lấy từ csv.Reader.FieldPos nên ô nhiều dòng vẫn báo đúng dòng bắt đầu của bản ghi. Mọi lỗi
// của file là *FileError; lỗi đọc từ r giữ nguyên.
func Read(r io.Reader, required []string, maxRows int) ([]Row, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	data = bytes.TrimPrefix(data, []byte(BOM))
	if !utf8.Valid(data) {
		return nil, fileErrorf("File phải là CSV mã hóa UTF-8")
	}
	// NUL là UTF-8 hợp lệ nhưng Postgres không nhận trong text: lọt xuống truy vấn tra mã / kiểm trùng (chạy trước
	// validator) là 500. Gặp NUL gần như chắc chắn là file nhị phân hoặc UTF-16 nên báo lỗi cả file.
	if i := bytes.IndexByte(data, 0); i >= 0 {
		line := bytes.Count(data[:i], []byte("\n")) + 1
		return nil, fileErrorf("Dòng %d chứa ký tự NUL: file phải là CSV văn bản mã hóa UTF-8", line)
	}
	cr := csv.NewReader(bytes.NewReader(data))
	cr.Comma = detectDelimiter(data)
	cr.FieldsPerRecord = -1 // dòng thiếu / thừa ô vẫn đọc được; ô thiếu coi là rỗng

	header, err := cr.Read()
	if errors.Is(err, io.EOF) {
		return nil, fileErrorf("File rỗng")
	}
	if err != nil {
		return nil, parseError(err)
	}
	index, err := headerIndex(header, required)
	if err != nil {
		return nil, err
	}

	var rows []Row
	for {
		record, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, parseError(err)
		}
		cells, blank := rowCells(record, index, required)
		if blank {
			continue
		}
		if len(rows) >= maxRows {
			return nil, fileErrorf("File vượt quá %d dòng dữ liệu", maxRows)
		}
		line, _ := cr.FieldPos(0)
		rows = append(rows, Row{Line: line, Cells: cells})
	}
	if len(rows) == 0 {
		return nil, fileErrorf("File không có dòng dữ liệu")
	}
	return rows, nil
}

// detectDelimiter chọn ';' nếu dòng header có nhiều ';' hơn ',' (Excel locale VN lưu bằng ';'), mặc định ','.
func detectDelimiter(data []byte) rune {
	line := data
	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		line = data[:i]
	}
	if bytes.Count(line, []byte(";")) > bytes.Count(line, []byte(",")) {
		return ';'
	}
	return ','
}

// headerIndex đổi header thành map tên cột → vị trí; thiếu cột bắt buộc hoặc trùng cột bắt buộc là lỗi file.
func headerIndex(header, required []string) (map[string]int, error) {
	index := make(map[string]int, len(header))
	for i, h := range header {
		name := strings.ToLower(strings.TrimSpace(h))
		if name == "" {
			continue
		}
		if _, dup := index[name]; dup {
			// Cột lạ trùng tên thì bỏ qua như mọi cột lạ; chỉ cột bắt buộc trùng mới mơ hồ.
			if slices.Contains(required, name) {
				return nil, fileErrorf("Header trùng cột %q", name)
			}
			continue
		}
		index[name] = i
	}
	var missing []string
	for _, col := range required {
		if _, ok := index[col]; !ok {
			missing = append(missing, col)
		}
	}
	if len(missing) > 0 {
		return nil, fileErrorf("Header thiếu cột: %s", strings.Join(missing, ", "))
	}
	return index, nil
}

// rowCells lấy ô của các cột bắt buộc (đã làm sạch); blank = mọi ô của dòng đều rỗng.
func rowCells(record []string, index map[string]int, required []string) (cells map[string]string, blank bool) {
	blank = true
	for _, cell := range record {
		if cleanCell(cell) != "" {
			blank = false
			break
		}
	}
	if blank {
		return nil, true
	}
	cells = make(map[string]string, len(required))
	for _, name := range required {
		if i := index[name]; i < len(record) {
			cells[name] = cleanCell(record[i])
		} else {
			cells[name] = ""
		}
	}
	return cells, false
}

// cleanCell đảo ngược việc ghi của export: gỡ ="…" rồi gỡ ' chống công thức, bỏ khoảng trắng hai đầu.
func cleanCell(s string) string {
	return strings.TrimSpace(Unsanitize(UnwrapExcelText(strings.TrimSpace(s))))
}

func parseError(err error) error {
	var pe *csv.ParseError
	if errors.As(err, &pe) {
		return fileErrorf("Dòng %d: định dạng CSV không hợp lệ (kiểm tra dấu ngoặc kép)", pe.StartLine)
	}
	return err
}
