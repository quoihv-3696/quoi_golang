package services

import (
	"errors"
	"fmt"
	"slices"
	"sort"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
)

// importColumnAlias đổi khóa lỗi của validator (theo id) sang cột CSV (theo mã).
var importColumnAlias = map[string]string{"department_id": "department_code", "category_id": "category_code"}

type rowColumn struct {
	row    int
	column string
}

// rowErrors gom lỗi từng dòng của file import. Mỗi ô (dòng + cột) chỉ giữ lỗi đầu tiên: lỗi tham chiếu / định dạng
// ra trước nên lỗi suy diễn của validator trên cùng ô (vd. "chọn phòng ban" khi mã không tìm thấy) bị bỏ.
type rowErrors struct {
	items []apperr.RowError
	seen  map[rowColumn]bool
}

func newRowErrors() *rowErrors { return &rowErrors{seen: map[rowColumn]bool{}} }

func (e *rowErrors) add(row int, column, message string) {
	key := rowColumn{row, column}
	if e.seen[key] {
		return
	}
	e.seen[key] = true
	e.items = append(e.items, apperr.RowError{Row: row, Column: column, Message: message})
}

func (e *rowErrors) has(row int, column string) bool { return e.seen[rowColumn{row, column}] }

// addFields đổi lỗi theo trường của validator thành lỗi theo cột, xếp theo thứ tự cột của file để kết quả ổn định.
func (e *rowErrors) addFields(row int, fields map[string]string, columns []string) {
	cols := make(map[string]string, len(fields))
	for key, msg := range fields {
		col := key
		if alias, ok := importColumnAlias[key]; ok {
			col = alias
		}
		cols[col] = msg
	}
	order := make([]string, 0, len(cols))
	for col := range cols {
		order = append(order, col)
	}
	pos := func(col string) int {
		if i := slices.Index(columns, col); i >= 0 {
			return i
		}
		return len(columns)
	}
	sort.Slice(order, func(i, j int) bool {
		if pi, pj := pos(order[i]), pos(order[j]); pi != pj {
			return pi < pj
		}
		return order[i] < order[j]
	})
	for _, col := range order {
		e.add(row, col, cols[col])
	}
}

// duplicate báo trùng trong file: key đã gặp ở dòng trước thì báo ở dòng này, message nêu dòng trước. Ô đã có lỗi
// không tính (không biết giá trị đúng).
func (e *rowErrors) duplicate(seen map[string]int, row int, column, key, label string) {
	if key == "" || e.has(row, column) {
		return
	}
	if first, ok := seen[key]; ok {
		e.add(row, column, fmt.Sprintf("%s trùng với dòng %d", label, first))
		return
	}
	seen[key] = row
}

// taken báo khóa đã có trong DB.
func (e *rowErrors) taken(set map[string]bool, row int, column, key, message string) {
	if key != "" && set[key] && !e.has(row, column) {
		e.add(row, column, message)
	}
}

func (e *rowErrors) count() int { return len(e.items) }

// err trả 422 import_invalid với tối đa MaxImportErrors lỗi đầu theo số dòng; nil nếu không có lỗi.
func (e *rowErrors) err() error {
	if len(e.items) == 0 {
		return nil
	}
	rows := slices.Clone(e.items)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Row < rows[j].Row })
	if len(rows) > dto.MaxImportErrors {
		rows = rows[:dto.MaxImportErrors]
	}
	return apperr.ImportInvalid(len(e.items), rows)
}

// fieldsOf lấy lỗi theo trường từ lỗi validate của validator có sẵn (nil nếu hợp lệ).
func fieldsOf(err error) map[string]string {
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		return appErr.Fields
	}
	return nil
}

// isDeadlock cho biết err là deadlock_detected (SQLSTATE 40P01) của Postgres.
func isDeadlock(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "40P01"
}
