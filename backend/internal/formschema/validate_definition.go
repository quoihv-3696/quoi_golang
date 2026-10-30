package formschema

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Giới hạn kích thước định nghĩa form (chặn JSON quá lớn lưu vào service_types.form_fields).
const (
	MaxFields       = 20
	maxLabelLen     = 200
	maxHelpLen      = 500
	maxOptions      = 50
	maxOptionLen    = 200
	maxTextLength   = 5000
	definitionField = "form_fields"
)

// keyPattern: key là tên trường trong form_data và application_documents.field_key (varchar 50), dạng snake_case.
var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,49}$`)

// ValidateDefinition kiểm định nghĩa form (đã Normalize) và trả mọi lỗi cùng lúc, khóa theo vị trí trường, vd.
// "form_fields[2].options"; rỗng = hợp lệ.
func ValidateDefinition(fields []Field) map[string]string {
	errs := map[string]string{}
	if len(fields) > MaxFields {
		errs[definitionField] = fmt.Sprintf("Tối đa %d trường thông tin", MaxFields)
		return errs
	}
	seen := map[string]bool{}
	for i, f := range fields {
		set := func(attr, reason string) { errs[fmt.Sprintf("%s[%d].%s", definitionField, i, attr)] = reason }
		switch {
		case f.Key == "":
			set("key", "Mã trường không được để trống")
		case !keyPattern.MatchString(f.Key):
			set("key", "Mã trường tối đa 50 ký tự, bắt đầu bằng chữ thường, chỉ gồm chữ thường không dấu, số và \"_\"")
		case seen[f.Key]:
			set("key", "Mã trường bị trùng với trường khác")
		}
		seen[f.Key] = true
		if reason := checkText(f.Label, "Nhãn", maxLabelLen, true); reason != "" {
			set("label", reason)
		}
		if f.Help != nil {
			if reason := checkText(*f.Help, "Hướng dẫn", maxHelpLen, false); reason != "" {
				set("help", reason)
			}
		}
		for _, name := range f.unknown {
			set(name, fmt.Sprintf("Thuộc tính %q không được hỗ trợ", name))
		}
		if !slices.Contains(Types, f.Type) {
			set("type", "Loại trường không hợp lệ")
			continue
		}
		for attr, reason := range checkConstraints(f) {
			set(attr, reason)
		}
	}
	return errs
}

// checkConstraints kiểm các ràng buộc tùy chọn có hợp với loại trường không.
func checkConstraints(f Field) map[string]string {
	errs := map[string]string{}
	if f.Type == TypeSelect {
		if reason := checkOptions(f.Options); reason != "" {
			errs["options"] = reason
		}
	} else if len(f.Options) > 0 {
		errs["options"] = "Chỉ trường lựa chọn (select) mới có danh sách lựa chọn"
	}
	if f.MaxLength != nil {
		switch {
		case f.Type != TypeText && f.Type != TypeTextarea:
			errs["max_length"] = "Chỉ trường văn bản (text, textarea) mới giới hạn độ dài"
		case *f.MaxLength < 1 || *f.MaxLength > maxTextLength:
			errs["max_length"] = fmt.Sprintf("Độ dài tối đa phải từ 1 đến %d ký tự", maxTextLength)
		}
	}
	switch {
	case f.Type != TypeNumber:
		const reason = "Chỉ trường số (number) mới có giá trị nhỏ nhất / lớn nhất"
		if f.Min != nil {
			errs["min"] = reason
		}
		if f.Max != nil {
			errs["max"] = reason
		}
	case f.Min != nil && f.Max != nil && *f.Min > *f.Max:
		errs["max"] = "Giá trị lớn nhất phải lớn hơn hoặc bằng giá trị nhỏ nhất"
	}
	if f.Multiple && f.Type != TypeFile {
		errs["multiple"] = "Chỉ trường tệp (file) mới cho nộp nhiều tệp"
	}
	return errs
}

func checkOptions(options []string) string {
	if len(options) == 0 || len(options) > maxOptions {
		return fmt.Sprintf("Trường lựa chọn phải có từ 1 đến %d lựa chọn", maxOptions)
	}
	seen := map[string]bool{}
	for _, o := range options {
		if reason := checkText(o, "Lựa chọn", maxOptionLen, true); reason != "" {
			return reason
		}
		lower := strings.ToLower(o)
		if seen[lower] {
			return fmt.Sprintf("Lựa chọn %q bị trùng", o)
		}
		seen[lower] = true
	}
	return ""
}

// checkText kiểm chuỗi người nhập một dòng: UTF-8 hợp lệ, không có ký tự điều khiển (NUL, xuống dòng, tab...), không
// rỗng (nếu bắt buộc) và không quá max ký tự.
func checkText(s, name string, max int, required bool) string {
	switch {
	case !utf8.ValidString(s) || strings.ContainsFunc(s, unicode.IsControl):
		return name + " chứa ký tự không hợp lệ"
	case required && s == "":
		return name + " không được để trống"
	case utf8.RuneCountInString(s) > max:
		return fmt.Sprintf("%s tối đa %d ký tự", name, max)
	}
	return ""
}
