package repository

import "strings"

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// containsPattern biến chuỗi người dùng nhập thành mẫu "chứa chuỗi" cho LIKE / ILIKE: thoát \ % _ để chúng được so
// như ký tự thường (Postgres mặc định dùng \ làm ký tự thoát của LIKE).
func containsPattern(s string) string {
	return "%" + likeEscaper.Replace(s) + "%"
}
