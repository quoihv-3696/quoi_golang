package storage

import (
	"path"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxFileNameRunes khớp cột application_documents.file_name varchar(255) (tính theo ký tự).
const maxFileNameRunes = 255

// sanitizeFileName làm sạch tên tệp gốc (chỉ để hiển thị) trước khi ghi DB: bỏ UTF-8 hỏng, ký tự điều khiển (kể cả
// NUL mà PostgreSQL không lưu được) và ký tự định dạng vô hình (vd. U+202E đảo chiều chữ để giả đuôi "gnp.exe" thành
// "exe.png"), chỉ giữ phần tên cuối (cả đường dẫn kiểu Windows), cắt còn tối đa 255 ký tự mà giữ đuôi tệp nếu được.
// Tên rỗng hoặc chỉ còn đuôi (".pdf") thì dùng "tep" + ext (ext là đuôi theo loại tệp đã nhận dạng).
func sanitizeFileName(name, ext string) string {
	name = strings.ToValidUTF8(name, "")
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(filepath.Base(strings.ReplaceAll(strings.TrimSpace(name), `\`, "/")))
	if name == "" || name == "." || name == ".." || name == "/" || strings.TrimSpace(strings.TrimSuffix(name, path.Ext(name))) == "" {
		return "tep" + ext
	}
	if utf8.RuneCountInString(name) <= maxFileNameRunes {
		return name
	}
	runes := []rune(name)
	suffix := []rune(path.Ext(name))
	if len(suffix) > 20 { // "đuôi" quá dài là một phần của tên, không giữ riêng
		suffix = nil
	}
	keep := maxFileNameRunes - len(suffix)
	return strings.TrimSpace(string(runes[:keep])) + string(suffix)
}
