// Package formschema định nghĩa các trường thông tin riêng của một dịch vụ (service_types.form_fields): phase 08 kiểm
// định nghĩa admin nhập, phase 12 dùng lại để kiểm dữ liệu công dân nộp.
package formschema

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
)

// Loại trường được hỗ trợ.
const (
	TypeText     = "text"
	TypeTextarea = "textarea"
	TypeNumber   = "number"
	TypeDate     = "date"
	TypeSelect   = "select"
	TypeCheckbox = "checkbox"
	TypeEmail    = "email"
	TypePhone    = "phone"
	TypeFile     = "file"
)

// Types là danh sách loại trường theo thứ tự hiển thị trên editor.
var Types = []string{TypeText, TypeTextarea, TypeNumber, TypeDate, TypeSelect, TypeCheckbox, TypeEmail, TypePhone, TypeFile}

// Field là một trường của form nộp hồ sơ. Ràng buộc tùy chọn chỉ hợp với một số loại: Options cho select, MaxLength cho
// text / textarea, Min / Max cho number, Multiple cho file (nhiều tệp). Active = false: ẩn khỏi form nộp mới nhưng giữ
// định nghĩa để bật lại; thiếu thì coi là true.
type Field struct {
	Key       string   `json:"key" example:"household_head"`
	Label     string   `json:"label" example:"Họ tên chủ hộ"`
	Type      string   `json:"type" enums:"text,textarea,number,date,select,checkbox,email,phone,file" example:"text"`
	Required  bool     `json:"required" example:"true"`
	Active    *bool    `json:"active" example:"true"`
	Help      *string  `json:"help,omitempty" example:"Ghi đúng như trên sổ hộ khẩu"`
	Options   []string `json:"options,omitempty"`
	MaxLength *int     `json:"max_length,omitempty" example:"255"`
	Min       *float64 `json:"min,omitempty"`
	Max       *float64 `json:"max,omitempty"`
	Multiple  bool     `json:"multiple,omitempty" example:"false"`

	unknown []string // thuộc tính lạ trong JSON gửi lên (vd. gõ nhầm "maxLength"), ValidateDefinition báo lỗi
}

// knownAttributes là tên thuộc tính JSON của Field, đọc từ tag để không phải giữ danh sách riêng.
var knownAttributes = func() map[string]bool {
	known := map[string]bool{}
	t := reflect.TypeFor[Field]()
	for i := range t.NumField() {
		if name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ","); name != "" && name != "-" {
			known[name] = true
		}
	}
	return known
}()

// UnmarshalJSON đọc như mặc định và ghi lại thuộc tính lạ: ràng buộc gõ sai tên không bị âm thầm bỏ qua.
func (f *Field) UnmarshalJSON(b []byte) error {
	type plain Field // không kèm method UnmarshalJSON, tránh gọi đệ quy
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	for name := range raw {
		if !knownAttributes[name] {
			p.unknown = append(p.unknown, name)
		}
	}
	slices.Sort(p.unknown)
	*f = Field(p)
	return nil
}

// IsActive cho biết trường còn hiển thị trên form nộp mới.
func (f Field) IsActive() bool {
	return f.Active == nil || *f.Active
}

// Normalize trả bản sao đã chuẩn hóa để lưu: bỏ khoảng trắng thừa, help rỗng thành không có, Active luôn có giá trị.
func Normalize(fields []Field) []Field {
	out := make([]Field, len(fields))
	for i, f := range fields {
		f.Key = strings.TrimSpace(f.Key)
		f.Label = strings.TrimSpace(f.Label)
		active := f.IsActive()
		f.Active = &active
		if f.Help != nil {
			if help := strings.TrimSpace(*f.Help); help != "" {
				f.Help = &help
			} else {
				f.Help = nil
			}
		}
		if f.Options != nil {
			options := make([]string, len(f.Options))
			for j, o := range f.Options {
				options[j] = strings.TrimSpace(o)
			}
			f.Options = options
		}
		out[i] = f
	}
	return out
}
