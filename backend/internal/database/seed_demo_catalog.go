package database

import (
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/formschema"
	m "github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// demoService là một dịch vụ demo: giấy tờ cần nộp là các trường file trong fields, requirements chỉ còn ghi chú.
type demoService struct {
	code, name, category, department string
	days                             int
	fee                              int64
	requirements                     string
	fields                           []formschema.Field
	assignees                        []string // khóa cán bộ phụ trách (cùng phòng ban)
}

// Ghi chú chung của các dịch vụ có nộp giấy tờ bản sao.
const noteOriginals = "Mang bản gốc các giấy tờ đã tải lên để đối chiếu khi nhận kết quả."

func seedDemoCatalog(tx *gorm.DB, org *demoOrganization) error {
	services := append(append([]demoService{}, demoResidenceIdentityServices...), demoJusticeTransportPowerServices...)
	for _, s := range services {
		category, department := org.categories[s.category], org.departments[s.department]
		svc := m.ServiceType{Code: s.code, Name: s.name, CategoryID: category.ID, DepartmentID: department.ID,
			ProcessingTimeDays: s.days, Fee: s.fee, IsActive: true, FormFields: m.MustJSON(formschema.Normalize(s.fields)),
			Description: ptr(fmt.Sprintf("Thủ tục %s thuộc nhóm \"%s\", nộp trực tuyến hoặc tại %s.",
				strings.ToLower(s.name), category.Name, department.Name))}
		if s.requirements != "" {
			svc.Requirements = ptr(s.requirements)
		}
		if err := tx.Create(&svc).Error; err != nil {
			return err
		}
		org.services[svc.Code] = &svc
		org.assignees[svc.Code] = s.assignees
		for _, key := range s.assignees {
			if err := tx.Create(&m.ServiceAssignment{StaffAccountID: org.staff[key].ID, ServiceTypeID: svc.ID}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

// Các hàm tạo trường cho dữ liệu demo; mọi trường mặc định bắt buộc và đang bật.

func textField(key, label string) formschema.Field {
	return formschema.Field{Key: key, Label: label, Type: formschema.TypeText, Required: true}
}

func dateField(key, label string) formschema.Field {
	return formschema.Field{Key: key, Label: label, Type: formschema.TypeDate, Required: true}
}

func selectField(key, label string, options ...string) formschema.Field {
	return formschema.Field{Key: key, Label: label, Type: formschema.TypeSelect, Required: true, Options: options}
}

// fileField là một giấy tờ cần nộp (pdf / jpg / png).
func fileField(key, label string) formschema.Field {
	return formschema.Field{Key: key, Label: label, Type: formschema.TypeFile, Required: true}
}

func optional(f formschema.Field) formschema.Field {
	f.Required = false
	return f
}

func multiple(f formschema.Field) formschema.Field {
	f.Multiple = true
	return f
}

func withHelp(f formschema.Field, help string) formschema.Field {
	f.Help = &help
	return f
}

// idCardCopy là bản sao thẻ căn cước của người nộp, dùng ở nhiều dịch vụ.
var idCardCopy = fileField("id_card_copy", "Bản sao thẻ căn cước của người nộp")
