package formschema_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/formschema"
)

// optional trả bản sao field không bắt buộc.
func optional(key, typ string) formschema.Field {
	f := field(key, typ)
	f.Required = false
	return f
}

func TestValidateData_FieldValues(t *testing.T) {
	selectField := formschema.Field{Key: "kind", Label: "Loại", Type: formschema.TypeSelect, Options: []string{"Nam", "Nữ"}}
	number := formschema.Field{Key: "n", Label: "Số", Type: formschema.TypeNumber, Min: ptr(1.0), Max: ptr(10.5)}
	short := formschema.Field{Key: "t", Label: "Tên", Type: formschema.TypeText, MaxLength: ptr(5)}
	cases := []struct {
		name    string
		field   formschema.Field
		data    string
		want    any    // giá trị lưu, nil = không lưu gì
		wantErr string // chuỗi con của lỗi theo key, rỗng = hợp lệ
	}{
		{"text hợp lệ được cắt khoảng trắng", field("t", formschema.TypeText), `{"t":"  Nguyễn Văn An "}`, "Nguyễn Văn An", ""},
		{"text bắt buộc mà thiếu", field("t", formschema.TypeText), `{}`, nil, "không được để trống"},
		{"text bắt buộc mà null", field("t", formschema.TypeText), `{"t":null}`, nil, "không được để trống"},
		{"text bắt buộc mà chỉ khoảng trắng", field("t", formschema.TypeText), `{"t":"   "}`, nil, "không được để trống"},
		{"text tùy chọn để rỗng", optional("t", formschema.TypeText), `{"t":""}`, nil, ""},
		{"text không phải chuỗi", field("t", formschema.TypeText), `{"t":5}`, nil, "phải là chuỗi"},
		{"text quá max_length", short, `{"t":"abcdef"}`, nil, "tối đa 5 ký tự"},
		{"text đúng max_length đếm theo ký tự", short, `{"t":"ăâêôơ"}`, "ăâêôơ", ""},
		{"text mặc định 255 ký tự", field("t", formschema.TypeText), `{"t":"` + strings.Repeat("a", 256) + `"}`, nil, "tối đa 255"},
		{"text chặn xuống dòng", field("t", formschema.TypeText), `{"t":"a\nb"}`, nil, "ký tự không hợp lệ"},
		{"text chặn NUL", field("t", formschema.TypeText), `{"t":"a\u0000b"}`, nil, "ký tự không hợp lệ"},
		{"textarea cho xuống dòng và tab", field("t", formschema.TypeTextarea), `{"t":"a\r\nb\tc"}`, "a\r\nb\tc", ""},
		{"textarea chặn NUL", field("t", formschema.TypeTextarea), `{"t":"a\u0000"}`, nil, "ký tự không hợp lệ"},
		{"textarea chặn ký tự điều khiển khác", field("t", formschema.TypeTextarea), `{"t":"a\u0007"}`, nil, "ký tự không hợp lệ"},
		{"text chặn ký tự đảo chiều chữ", field("t", formschema.TypeText), `{"t":"abc\u202edef"}`, nil, "ký tự không hợp lệ"},
		{"textarea chặn ký tự cô lập hướng chữ", field("t", formschema.TypeTextarea), `{"t":"a\u2066b\u2069"}`, nil, "ký tự không hợp lệ"},
		{"text giữ zero-width joiner của emoji", field("t", formschema.TypeText), `{"t":"👨\u200d👩"}`, "👨\u200d👩", ""},
		{"textarea mặc định 2000 ký tự", field("t", formschema.TypeTextarea), `{"t":"` + strings.Repeat("a", 2001) + `"}`, nil, "tối đa 2000"},
		{"textarea đúng 2000 ký tự", field("t", formschema.TypeTextarea), `{"t":"` + strings.Repeat("ạ", 2000) + `"}`, strings.Repeat("ạ", 2000), ""},
		{"number hợp lệ", number, `{"n":2.5}`, 2.5, ""},
		{"number đúng max", number, `{"n":10.5}`, 10.5, ""},
		{"number đúng min", number, `{"n":1}`, 1.0, ""},
		{"number dưới min", number, `{"n":0.9}`, nil, "từ 1 đến 10.5"},
		{"number trên max", number, `{"n":11}`, nil, "từ 1 đến 10.5"},
		{"number là chuỗi", number, `{"n":"2"}`, nil, "phải là số"},
		{"number tràn float", field("n", formschema.TypeNumber), `{"n":1e999}`, nil, "số hợp lệ"},
		{"number chỉ có min", formschema.Field{Key: "n", Label: "Số", Type: formschema.TypeNumber, Min: ptr(0.0)}, `{"n":-1}`, nil, "từ 0 trở lên"},
		{"number chỉ có max", formschema.Field{Key: "n", Label: "Số", Type: formschema.TypeNumber, Max: ptr(5.0)}, `{"n":6}`, nil, "từ 5 trở xuống"},
		{"date hợp lệ", field("d", formschema.TypeDate), `{"d":"2026-02-28"}`, "2026-02-28", ""},
		{"date không có thật", field("d", formschema.TypeDate), `{"d":"2026-02-30"}`, nil, "ngày hợp lệ"},
		{"date sai định dạng", field("d", formschema.TypeDate), `{"d":"28/02/2026"}`, nil, "ngày hợp lệ"},
		{"date không phải chuỗi", field("d", formschema.TypeDate), `{"d":20260228}`, nil, "YYYY-MM-DD"},
		{"select hợp lệ", selectField, `{"kind":"Nữ"}`, "Nữ", ""},
		{"select ngoài options", selectField, `{"kind":"Khác"}`, nil, "lựa chọn"},
		{"select không phân biệt hoa thường thì sai", selectField, `{"kind":"nam"}`, nil, "lựa chọn"},
		{"checkbox true", field("c", formschema.TypeCheckbox), `{"c":true}`, true, ""},
		{"checkbox required mà false", field("c", formschema.TypeCheckbox), `{"c":false}`, nil, "phải được tích"},
		{"checkbox required mà thiếu", field("c", formschema.TypeCheckbox), `{}`, nil, "phải được tích"},
		{"checkbox tùy chọn false", optional("c", formschema.TypeCheckbox), `{"c":false}`, false, ""},
		{"checkbox tùy chọn không gửi lưu false", optional("c", formschema.TypeCheckbox), `{}`, false, ""},
		{"checkbox tùy chọn null lưu false", optional("c", formschema.TypeCheckbox), `{"c":null}`, false, ""},
		{"checkbox không phải bool", field("c", formschema.TypeCheckbox), `{"c":"true"}`, nil, "true hoặc false"},
		{"email chữ hoa lưu chữ thường", field("e", formschema.TypeEmail), `{"e":" An.Nguyen@Example.COM "}`, "an.nguyen@example.com", ""},
		{"email sai", field("e", formschema.TypeEmail), `{"e":"khong-phai-email"}`, nil, "email hợp lệ"},
		{"email dạng Tên <email> bị từ chối", field("e", formschema.TypeEmail), `{"e":"An <an@example.com>"}`, nil, "email hợp lệ"},
		{"email quá 255", field("e", formschema.TypeEmail), `{"e":"` + strings.Repeat("a", 250) + `@example.com"}`, nil, "email hợp lệ"},
		{"email không phải chuỗi", field("e", formschema.TypeEmail), `{"e":1}`, nil, "không hợp lệ"},
		{"phone chuẩn hóa +84", field("p", formschema.TypePhone), `{"p":"+84 912 345 678"}`, "0912345678", ""},
		{"phone nước ngoài", field("p", formschema.TypePhone), `{"p":"001 202 555 0123"}`, "+12025550123", ""},
		{"phone sai", field("p", formschema.TypePhone), `{"p":"0912"}`, nil, "số điện thoại hợp lệ"},
		{"phone không phải chuỗi", field("p", formschema.TypePhone), `{"p":912345678}`, nil, "không hợp lệ"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sub, errs := formschema.ValidateData([]formschema.Field{tc.field}, tc.data, nil)
			if tc.wantErr != "" {
				if got := errs[tc.field.Key]; !strings.Contains(got, tc.wantErr) || len(errs) != 1 {
					t.Fatalf("lỗi = %v, muốn đúng một lỗi ở %s chứa %q", errs, tc.field.Key, tc.wantErr)
				}
				return
			}
			if len(errs) != 0 {
				t.Fatalf("lỗi ngoài ý muốn: %v", errs)
			}
			got, stored := sub.Values[tc.field.Key]
			if tc.want == nil && stored || tc.want != nil && !reflect.DeepEqual(got, tc.want) {
				t.Errorf("giá trị lưu = %#v (có: %v), muốn %#v", got, stored, tc.want)
			}
		})
	}
}

func TestValidateData_FormDataMustBeJSONObject(t *testing.T) {
	for _, raw := range []string{"", "không phải json", "[]", `"text"`, "null", "5", `{"a":1}{"b":2}`, `{"a":1} x`, `{"a":"` + "\xff" + `"}`} {
		_, errs := formschema.ValidateData(nil, raw, nil)
		if errs["form_data"] == "" || len(errs) != 1 {
			t.Errorf("form_data %q: lỗi = %v, muốn đúng một lỗi ở form_data", raw, errs)
		}
	}
	if _, errs := formschema.ValidateData(nil, `{}`, nil); len(errs) != 0 {
		t.Errorf("object rỗng với form không trường phải hợp lệ: %v", errs)
	}
}

func TestValidateData_KeysAndActiveFields(t *testing.T) {
	fields := []formschema.Field{
		field("name", formschema.TypeText),
		{Key: "old", Label: "Cũ", Type: formschema.TypeText, Required: true, Active: ptr(false)},
		{Key: "old_file", Label: "Tệp cũ", Type: formschema.TypeFile, Required: true, Active: ptr(false)},
		optional("note", formschema.TypeText),
	}
	sub, errs := formschema.ValidateData(fields, `{"name":"An","old":"bỏ qua","stray":1}`, nil)
	if len(errs) != 1 || errs["stray"] == "" {
		t.Fatalf("lỗi = %v, muốn đúng một lỗi cho key lạ stray (trường đã tắt bị bỏ qua, không bắt buộc)", errs)
	}
	if _, ok := sub.Values["old"]; ok {
		t.Error("giá trị của trường đã tắt phải bị bỏ")
	}

	sub, errs = formschema.ValidateData(fields, `{"name":"An","old":"x","old_file":"file_1"}`, nil)
	if len(errs) != 0 || !reflect.DeepEqual(sub.Values, map[string]any{"name": "An"}) {
		t.Errorf("values = %v, lỗi = %v; muốn chỉ có name", sub.Values, errs)
	}
	var keys []string
	for _, f := range sub.Fields {
		keys = append(keys, f.Key)
		if f.Active == nil || !*f.Active {
			t.Errorf("bản chụp trường %s phải có active = true", f.Key)
		}
	}
	if !reflect.DeepEqual(keys, []string{"name", "note"}) {
		t.Errorf("bản chụp = %v, muốn chỉ các trường đang bật theo thứ tự", keys)
	}
}

// form_data nhồi rất nhiều key lạ: một lỗi chung ở form_data, không phải một lỗi cho mỗi key (response và bộ nhớ không
// phình theo số key client gửi).
func TestValidateData_TooManyKeysIsOneError(t *testing.T) {
	fields := []formschema.Field{field("name", formschema.TypeText)}
	var b strings.Builder
	b.WriteString(`{"name":"An"`)
	for i := range formschema.MaxFields {
		fmt.Fprintf(&b, `,"k%d":1`, i)
	}
	b.WriteString("}")
	_, errs := formschema.ValidateData(fields, b.String(), nil)
	if len(errs) != 1 || !strings.Contains(errs["form_data"], "quá nhiều") {
		t.Fatalf("có %d lỗi (%.200v), muốn đúng một lỗi ở form_data", len(errs), errs)
	}

	// Không quá MaxFields key thì vẫn báo lỗi theo từng key lạ.
	_, errs = formschema.ValidateData(fields, `{"name":"An","stray":1}`, nil)
	if len(errs) != 1 || errs["stray"] == "" {
		t.Errorf("lỗi = %v, muốn lỗi theo key stray", errs)
	}
}

func TestValidateData_ReportsEveryFieldAtOnce(t *testing.T) {
	fields := []formschema.Field{field("a", formschema.TypeText), field("b", formschema.TypeDate), field("c", formschema.TypeCheckbox)}
	_, errs := formschema.ValidateData(fields, `{"b":"hôm nay"}`, nil)
	if len(errs) != 3 {
		t.Errorf("lỗi = %v, muốn 3 lỗi (a, b, c)", errs)
	}
}
