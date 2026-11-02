package formschema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"unicode/utf8"
)

// formDataField là khóa lỗi khi form_data không đọc được (không phải JSON hợp lệ hoặc không phải object).
const formDataField = "form_data"

// Submission là dữ liệu công dân nộp sau khi kiểm và chuẩn hóa theo form của dịch vụ.
type Submission struct {
	// Values gồm trường không phải file có nhập, đã chuẩn hóa (lưu vào applications.form_data); checkbox luôn có giá
	// trị (không gửi = false).
	Values map[string]any
	// Files: key trường file → tên các ô tệp (part) trường dùng, theo thứ tự công dân gửi.
	Files map[string][]string
	// Fields là bản chụp các trường đang bật lúc nộp (lưu vào applications.form_fields).
	Fields []Field
}

// ValidateData kiểm form_data (chuỗi JSON) và tên các ô tệp đã nhận (partNames) theo fields của dịch vụ, trả mọi lỗi cùng
// lúc dạng key trường → lý do (rỗng = hợp lệ). Chỉ trường đang bật được tính: giá trị cho trường đã tắt bị bỏ qua (form
// đổi trong lúc công dân điền), key không có trong form thì báo lỗi. null / chuỗi rỗng = chưa nhập.
// Ô tệp không trường nào dùng được báo lỗi theo tên ô; trường file trỏ tới ô không gửi, hoặc một ô bị dùng hai lần thì báo
// lỗi ở trường.
func ValidateData(fields []Field, rawFormData string, partNames []string) (Submission, map[string]string) {
	fields = Normalize(fields)
	sub := Submission{Values: map[string]any{}, Files: map[string][]string{}, Fields: []Field{}}
	for _, f := range fields {
		if f.IsActive() {
			sub.Fields = append(sub.Fields, f)
		}
	}
	errs := map[string]string{}
	data, reason := parseFormData(rawFormData)
	if reason != "" {
		errs[formDataField] = reason
		return sub, errs
	}

	// Form hợp lệ không có nhiều key hơn số trường của dịch vụ (≤ MaxFields): quá số đó thì báo một lỗi chung thay vì
	// một lỗi cho mỗi key lạ, để form_data nhồi rất nhiều key không làm phình bộ nhớ và response theo số key.
	if len(data) > max(len(fields), MaxFields) {
		errs[formDataField] = fmt.Sprintf("form_data có quá nhiều key (%d), biểu mẫu của dịch vụ chỉ có %d trường",
			len(data), len(sub.Fields))
		return sub, errs
	}

	known := map[string]bool{}
	for _, f := range fields {
		known[f.Key] = true
	}
	for key := range data {
		if !known[key] {
			errs[key] = "Trường này không có trong biểu mẫu của dịch vụ"
		}
	}

	parts := newPartSet(partNames, errs)
	for _, f := range fields {
		if f.Type == TypeFile && !f.IsActive() {
			parts.ignore(data[f.Key])
		}
	}
	for _, f := range sub.Fields {
		raw := data[f.Key]
		if f.Type == TypeFile {
			files, reason := parts.claim(f, raw)
			if reason != "" {
				errs[f.Key] = reason
			} else if len(files) > 0 {
				sub.Files[f.Key] = files
			}
			continue
		}
		value, reason := checkValue(f, raw)
		if reason != "" {
			errs[f.Key] = reason
		} else if value != nil {
			sub.Values[f.Key] = value
		}
	}
	parts.reportUnclaimed(errs)
	return sub, errs
}

// parseFormData đọc form_data thành object; số giữ dạng json.Number để kiểm hữu hạn / khoảng theo từng trường.
func parseFormData(raw string) (map[string]any, string) {
	if !utf8.ValidString(raw) {
		return nil, "form_data chứa ký tự không hợp lệ"
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(raw)))
	dec.UseNumber()
	var data map[string]any
	if err := dec.Decode(&data); err != nil || data == nil {
		return nil, "form_data phải là một object JSON, vd. {\"ten_truong\":\"giá trị\"}"
	}
	if _, err := dec.Token(); err != io.EOF { // còn dữ liệu thừa sau object
		return nil, "form_data phải là một object JSON, vd. {\"ten_truong\":\"giá trị\"}"
	}
	return data, ""
}
