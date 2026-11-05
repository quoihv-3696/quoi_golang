package csvio

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"io"
)

// Column là một cột của file CSV. Text = true: ô chỉ gồm chữ số và '-' (CCCD, SĐT, mã, ngày sinh) được bọc ="…" để
// Excel không đổi thành số hay ngày.
type Column struct {
	Name string
	Text bool
}

// Writer ghi CSV UTF-8 có BOM: mọi ô qua Sanitize (chống CSV injection), cột Text thêm ExcelText sau Sanitize.
// Không dùng chung giữa các goroutine.
type Writer struct {
	bw   *bufio.Writer
	cw   *csv.Writer
	cols []Column
	err  error // lỗi flush xuống io.Writer
}

// NewWriter ghi BOM và header vào bộ đệm, CHƯA ghi gì xuống w: nhờ vậy người gọi đọc xong lô đầu rồi mới Flush thì
// response HTTP mới commit, lỗi ở lô đầu vẫn trả được JSON. Bộ đệm đầy thì tự đẩy xuống w. Lỗi ghi nhận ở Flush / Error.
func NewWriter(w io.Writer, cols []Column) (*Writer, error) {
	bw := bufio.NewWriter(w)
	if _, err := bw.WriteString(BOM); err != nil {
		return nil, fmt.Errorf("ghi BOM: %w", err)
	}
	cw := csv.NewWriter(bw)
	header := make([]string, len(cols))
	for i, c := range cols {
		header[i] = c.Name
	}
	if err := cw.Write(header); err != nil {
		return nil, fmt.Errorf("ghi header: %w", err)
	}
	return &Writer{bw: bw, cw: cw, cols: cols}, nil
}

// Write ghi một dòng; số ô phải bằng số cột.
func (w *Writer) Write(row []string) error {
	if len(row) != len(w.cols) {
		return fmt.Errorf("dòng có %d ô, header có %d cột", len(row), len(w.cols))
	}
	out := make([]string, len(row))
	for i, v := range row {
		v = Sanitize(v)
		if w.cols[i].Text {
			v = ExcelText(v)
		}
		out[i] = v
	}
	return w.cw.Write(out)
}

// Flush đẩy phần đang đệm xuống io.Writer. Kiểm lỗi bằng Error.
func (w *Writer) Flush() {
	w.cw.Flush()
	if err := w.bw.Flush(); err != nil && w.err == nil {
		w.err = err
	}
}

// Error là lỗi ghi đầu tiên (của csv hoặc của io.Writer bên dưới, sau Flush).
func (w *Writer) Error() error {
	if err := w.cw.Error(); err != nil {
		return err
	}
	return w.err
}
