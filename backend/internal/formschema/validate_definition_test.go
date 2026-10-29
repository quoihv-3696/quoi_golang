package formschema_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/formschema"
)

func ptr[T any](v T) *T { return &v }

func field(key, typ string) formschema.Field {
	return formschema.Field{Key: key, Label: "Nhãn " + key, Type: typ, Required: true}
}

func TestValidateDefinition_AcceptsEveryTypeWithMatchingConstraints(t *testing.T) {
	fields := []formschema.Field{
		{Key: "full_name", Label: "Họ tên", Type: formschema.TypeText, MaxLength: ptr(100), Help: ptr("Ghi có dấu")},
		{Key: "note", Label: "Ghi chú", Type: formschema.TypeTextarea, MaxLength: ptr(5000)},
		{Key: "area", Label: "Diện tích", Type: formschema.TypeNumber, Min: ptr(0.5), Max: ptr(0.5)},
		field("birth_date", formschema.TypeDate),
		{Key: "gender", Label: "Giới tính", Type: formschema.TypeSelect, Options: []string{"Nam", "Nữ"}},
		field("agree", formschema.TypeCheckbox),
		field("email", formschema.TypeEmail),
		field("phone", formschema.TypePhone),
		{Key: "id_copy", Label: "Bản sao căn cước", Type: formschema.TypeFile, Multiple: true, Active: ptr(false)},
	}
	if errs := formschema.ValidateDefinition(formschema.Normalize(fields)); len(errs) != 0 {
		t.Fatalf("định nghĩa hợp lệ bị báo lỗi: %v", errs)
	}
	if len(formschema.ValidateDefinition(nil)) != 0 {
		t.Error("form không có trường nào phải hợp lệ")
	}
}

func TestValidateDefinition_RejectsInvalidField(t *testing.T) {
	tooMany := make([]formschema.Field, formschema.MaxFields+1)
	for i := range tooMany {
		tooMany[i] = field("f"+strings.Repeat("x", i), formschema.TypeText)
	}
	manyOptions := make([]string, 51)
	for i := range manyOptions {
		manyOptions[i] = "Lựa chọn " + strings.Repeat("a", i+1)
	}
	cases := []struct {
		name     string
		fields   []formschema.Field
		wantKey  string
		wantText string
	}{
		{"quá 20 trường", tooMany, "form_fields", "Tối đa 20"},
		{"key rỗng", []formschema.Field{field("", formschema.TypeText)}, "form_fields[0].key", "không được để trống"},
		{"key viết hoa", []formschema.Field{field("FullName", formschema.TypeText)}, "form_fields[0].key", "chữ thường không dấu"},
		{"key bắt đầu bằng số", []formschema.Field{field("1st", formschema.TypeText)}, "form_fields[0].key", "bắt đầu bằng chữ thường"},
		{"key quá 50 ký tự", []formschema.Field{field("a"+strings.Repeat("b", 50), formschema.TypeText)}, "form_fields[0].key", "tối đa 50"},
		{"key trùng", []formschema.Field{field("name", formschema.TypeText), field("name", formschema.TypeDate)}, "form_fields[1].key", "trùng"},
		{"nhãn rỗng", []formschema.Field{{Key: "a", Type: formschema.TypeText}}, "form_fields[0].label", "không được để trống"},
		{"nhãn quá dài", []formschema.Field{{Key: "a", Label: strings.Repeat("ạ", 201), Type: formschema.TypeText}}, "form_fields[0].label", "tối đa 200"},
		{"nhãn có NUL", []formschema.Field{{Key: "a", Label: "a\x00b", Type: formschema.TypeText}}, "form_fields[0].label", "không hợp lệ"},
		{"nhãn xuống dòng", []formschema.Field{{Key: "a", Label: "a\nb", Type: formschema.TypeText}}, "form_fields[0].label", "không hợp lệ"},
		{"option có tab", []formschema.Field{{Key: "a", Label: "A", Type: formschema.TypeSelect, Options: []string{"x\ty"}}}, "form_fields[0].options", "không hợp lệ"},
		{"help quá dài", []formschema.Field{{Key: "a", Label: "A", Type: formschema.TypeText, Help: ptr(strings.Repeat("x", 501))}}, "form_fields[0].help", "tối đa 500"},
		{"loại lạ", []formschema.Field{field("a", "radio")}, "form_fields[0].type", "không hợp lệ"},
		{"select thiếu options", []formschema.Field{field("a", formschema.TypeSelect)}, "form_fields[0].options", "từ 1 đến 50"},
		{"select quá 50 options", []formschema.Field{{Key: "a", Label: "A", Type: formschema.TypeSelect, Options: manyOptions}}, "form_fields[0].options", "từ 1 đến 50"},
		{"option rỗng", []formschema.Field{{Key: "a", Label: "A", Type: formschema.TypeSelect, Options: []string{"Có", "  "}}}, "form_fields[0].options", "không được để trống"},
		{"option trùng (khác hoa thường)", []formschema.Field{{Key: "a", Label: "A", Type: formschema.TypeSelect, Options: []string{"Nam", "nam"}}}, "form_fields[0].options", "bị trùng"},
		{"options ở trường text", []formschema.Field{{Key: "a", Label: "A", Type: formschema.TypeText, Options: []string{"x"}}}, "form_fields[0].options", "Chỉ trường lựa chọn"},
		{"max_length ở trường số", []formschema.Field{{Key: "a", Label: "A", Type: formschema.TypeNumber, MaxLength: ptr(10)}}, "form_fields[0].max_length", "Chỉ trường văn bản"},
		{"max_length bằng 0", []formschema.Field{{Key: "a", Label: "A", Type: formschema.TypeText, MaxLength: ptr(0)}}, "form_fields[0].max_length", "từ 1 đến 5000"},
		{"max_length quá lớn", []formschema.Field{{Key: "a", Label: "A", Type: formschema.TypeTextarea, MaxLength: ptr(5001)}}, "form_fields[0].max_length", "từ 1 đến 5000"},
		{"min ở trường ngày", []formschema.Field{{Key: "a", Label: "A", Type: formschema.TypeDate, Min: ptr(1.0)}}, "form_fields[0].min", "Chỉ trường số"},
		{"max ở trường text", []formschema.Field{{Key: "a", Label: "A", Type: formschema.TypeText, Max: ptr(1.0)}}, "form_fields[0].max", "Chỉ trường số"},
		{"min lớn hơn max", []formschema.Field{{Key: "a", Label: "A", Type: formschema.TypeNumber, Min: ptr(5.0), Max: ptr(1.0)}}, "form_fields[0].max", "lớn hơn hoặc bằng"},
		{"multiple ở trường text", []formschema.Field{{Key: "a", Label: "A", Type: formschema.TypeText, Multiple: true}}, "form_fields[0].multiple", "Chỉ trường tệp"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := formschema.ValidateDefinition(formschema.Normalize(tc.fields))
			got, ok := errs[tc.wantKey]
			if !ok || !strings.Contains(got, tc.wantText) {
				t.Errorf("lỗi = %v, muốn %s chứa %q", errs, tc.wantKey, tc.wantText)
			}
		})
	}
}

func TestValidateDefinition_ReportsEveryFieldAtOnce(t *testing.T) {
	errs := formschema.ValidateDefinition([]formschema.Field{field("ok", formschema.TypeText), {Key: "Bad", Type: "x"}})
	for _, key := range []string{"form_fields[1].key", "form_fields[1].label", "form_fields[1].type"} {
		if _, ok := errs[key]; !ok {
			t.Errorf("thiếu lỗi %s trong %v", key, errs)
		}
	}
	if len(errs) != 3 {
		t.Errorf("số lỗi = %d (%v), muốn 3 (trường hợp lệ không bị báo)", len(errs), errs)
	}
}

func TestNormalize_TrimsAndDefaultsActive(t *testing.T) {
	in := []formschema.Field{{Key: " name ", Label: " Họ tên ", Type: "text", Help: ptr("   "), Options: []string{" A "}},
		{Key: "b", Label: "B", Type: "file", Active: ptr(false)}}
	out := formschema.Normalize(in)
	if out[0].Key != "name" || out[0].Label != "Họ tên" || out[0].Help != nil || out[0].Options[0] != "A" {
		t.Errorf("Normalize = %+v, muốn đã bỏ khoảng trắng và help rỗng thành nil", out[0])
	}
	if out[0].Active == nil || !*out[0].Active || out[1].Active == nil || *out[1].Active {
		t.Errorf("active = %v / %v, muốn true khi thiếu và giữ false", out[0].Active, out[1].Active)
	}
	if in[0].Key != " name " {
		t.Error("Normalize không được sửa slice gốc")
	}
}

// Thuộc tính lạ (gõ nhầm tên ràng buộc) bị báo theo đúng tên, không âm thầm bỏ qua; JSON null thành form rỗng.
func TestValidateDefinition_RejectsUnknownAttributes(t *testing.T) {
	var fields []formschema.Field
	body := `[{"key":"note","label":"Ghi chú","type":"text","required":true,"maxLength":10,"option":["x"]}]`
	if err := json.Unmarshal([]byte(body), &fields); err != nil {
		t.Fatal(err)
	}
	errs := formschema.ValidateDefinition(formschema.Normalize(fields))
	if errs["form_fields[0].maxLength"] == "" || errs["form_fields[0].option"] == "" || len(errs) != 2 {
		t.Errorf("lỗi = %v; muốn báo maxLength và option", errs)
	}
	if err := json.Unmarshal([]byte("null"), &fields); err != nil || len(formschema.Normalize(fields)) != 0 {
		t.Errorf("form_fields null: %v, %v; muốn form rỗng", fields, err)
	}
	stored, _ := json.Marshal(formschema.Normalize([]formschema.Field{{Key: "a", Label: "A", Type: "text"}}))
	if strings.Contains(string(stored), "unknown") {
		t.Errorf("JSON lưu = %s; không được lộ trường nội bộ", stored)
	}
}
