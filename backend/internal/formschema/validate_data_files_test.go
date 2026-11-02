package formschema_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/formschema"
)

func TestValidateData_Files(t *testing.T) {
	single := field("cccd", formschema.TypeFile)
	multi := formschema.Field{Key: "proof", Label: "Minh chứng", Type: formschema.TypeFile, Multiple: true, Required: true}
	optFile := optional("extra", formschema.TypeFile)
	cases := []struct {
		name      string
		fields    []formschema.Field
		data      string
		parts     []string
		wantFiles map[string][]string
		wantErrs  map[string]string // key → chuỗi con của lỗi
	}{
		{"một tệp", []formschema.Field{single}, `{"cccd":"file_1"}`, []string{"file_1"}, map[string][]string{"cccd": {"file_1"}}, nil},
		{"nhiều tệp giữ thứ tự", []formschema.Field{multi}, `{"proof":["file_3","file_2"]}`, []string{"file_2", "file_3"},
			map[string][]string{"proof": {"file_3", "file_2"}}, nil},
		{"multiple nhận cả chuỗi", []formschema.Field{multi}, `{"proof":"file_1"}`, []string{"file_1"}, map[string][]string{"proof": {"file_1"}}, nil},
		{"hai trường hai ô", []formschema.Field{single, multi}, `{"cccd":"file_1","proof":["file_2"]}`, []string{"file_1", "file_2"},
			map[string][]string{"cccd": {"file_1"}, "proof": {"file_2"}}, nil},
		{"tùy chọn không gửi", []formschema.Field{optFile}, `{}`, nil, map[string][]string{}, nil},
		{"tùy chọn mảng rỗng / null / chuỗi rỗng", []formschema.Field{optFile}, `{"extra":[]}`, nil, map[string][]string{}, nil},
		{"bắt buộc mà thiếu", []formschema.Field{single}, `{}`, nil, nil, map[string]string{"cccd": "ít nhất một tệp"}},
		{"bắt buộc mà null", []formschema.Field{single}, `{"cccd":null}`, nil, nil, map[string]string{"cccd": "ít nhất một tệp"}},
		{"bắt buộc mà mảng rỗng", []formschema.Field{multi}, `{"proof":[]}`, nil, nil, map[string]string{"proof": "ít nhất một tệp"}},
		{"trỏ tới ô không gửi", []formschema.Field{single}, `{"cccd":"file_4"}`, []string{"file_1"},
			nil, map[string]string{"cccd": "file_4", "file_1": "không thuộc trường nào"}},
		{"mảng cho trường một tệp", []formschema.Field{single}, `{"cccd":["file_1"]}`, []string{"file_1"},
			nil, map[string]string{"cccd": "chỉ nhận một tệp", "file_1": "không thuộc trường nào"}},
		{"một ô dùng cho hai trường", []formschema.Field{single, multi}, `{"cccd":"file_1","proof":["file_1"]}`, []string{"file_1"},
			nil, map[string]string{"proof": "đã được trường \"cccd\" dùng"}},
		{"một ô dùng hai lần trong một trường", []formschema.Field{multi}, `{"proof":["file_1","file_1"]}`, []string{"file_1"},
			nil, map[string]string{"proof": "hai lần"}},
		{"ô thừa không trường nào dùng", []formschema.Field{single}, `{"cccd":"file_1"}`, []string{"file_1", "file_3"},
			nil, map[string]string{"file_3": "không thuộc trường nào"}},
		{"ô gửi hai lần", []formschema.Field{single}, `{"cccd":"file_1"}`, []string{"file_1", "file_1"},
			nil, map[string]string{"file_1": "gửi nhiều lần"}},
		{"phần tử mảng không phải chuỗi", []formschema.Field{multi}, `{"proof":[1]}`, []string{"file_1"},
			nil, map[string]string{"proof": "danh sách tên ô tệp", "file_1": "không thuộc trường nào"}},
		{"giá trị không phải chuỗi", []formschema.Field{single}, `{"cccd":7}`, nil, nil, map[string]string{"cccd": "tên ô tệp"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sub, errs := formschema.ValidateData(tc.fields, tc.data, tc.parts)
			if len(tc.wantErrs) > 0 {
				if len(errs) != len(tc.wantErrs) {
					t.Fatalf("lỗi = %v, muốn các key %v", errs, tc.wantErrs)
				}
				for key, part := range tc.wantErrs {
					if !strings.Contains(errs[key], part) {
						t.Errorf("lỗi %s = %q, muốn chứa %q", key, errs[key], part)
					}
				}
				return
			}
			if len(errs) != 0 {
				t.Fatalf("lỗi ngoài ý muốn: %v", errs)
			}
			if !reflect.DeepEqual(sub.Files, tc.wantFiles) {
				t.Errorf("files = %v, muốn %v", sub.Files, tc.wantFiles)
			}
			if len(sub.Values) != 0 {
				t.Errorf("trường file không được vào values: %v", sub.Values)
			}
		})
	}
}

// Trường file đã tắt: ô tệp chỉ nó nhắc tới bị bỏ qua (không lỗi, không vào files); ô không ai nhắc vẫn báo lỗi.
func TestValidateData_FilePartOfInactiveFieldIsIgnored(t *testing.T) {
	inactive := formschema.Field{Key: "old", Label: "Cũ", Type: formschema.TypeFile, Required: true, Multiple: true, Active: ptr(false)}
	active := optional("cccd", formschema.TypeFile)
	fields := []formschema.Field{active, inactive}

	sub, errs := formschema.ValidateData(fields, `{"cccd":"file_1","old":["file_2","file_3"]}`, []string{"file_1", "file_2", "file_3"})
	if len(errs) != 0 || !reflect.DeepEqual(sub.Files, map[string][]string{"cccd": {"file_1"}}) {
		t.Errorf("files = %v, lỗi = %v; muốn chỉ cccd, không lỗi", sub.Files, errs)
	}
	_, errs = formschema.ValidateData(fields, `{"old":"file_2"}`, []string{"file_2", "file_9"})
	if len(errs) != 1 || errs["file_9"] == "" {
		t.Errorf("lỗi = %v, muốn đúng một lỗi cho ô file_9 không ai dùng", errs)
	}
}
