package database_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/database"
	"github.com/awesome-academy/quoi_golang/backend/internal/formschema"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Danh mục demo phải qua đúng luật admin nhập (formschema), cán bộ phụ trách cùng phòng với dịch vụ, và hồ sơ demo
// khai đúng các trường đang bật của dịch vụ — sửa seed sai là test này báo, không đợi tới lúc demo.
func TestSeed_DemoCatalogFollowsServiceRules(t *testing.T) {
	db := testutil.DB(t)
	if _, err := database.Seed(context.Background(), db, database.SeedOptions{Demo: true}); err != nil {
		t.Fatal(err)
	}

	var categories []models.ServiceCategory
	db.Order("sort_order").Find(&categories)
	for i, c := range categories {
		if c.SortOrder != i+1 || c.Description == nil {
			t.Errorf("nhóm %s: sort_order %d, mô tả %v; muốn thứ tự 1..5 và có mô tả", c.Code, c.SortOrder, c.Description)
		}
	}

	var services []models.ServiceType
	db.Find(&services)
	fieldsByService := map[uint][]formschema.Field{}
	for _, s := range services {
		var fields []formschema.Field
		if err := json.Unmarshal(s.FormFields, &fields); err != nil {
			t.Fatalf("form_fields của %s: %v", s.Code, err)
		}
		if errs := formschema.ValidateDefinition(fields); len(errs) > 0 {
			t.Errorf("form_fields của %s sai luật: %v", s.Code, errs)
		}
		fieldsByService[s.ID] = fields
	}

	var mismatched int64
	db.Model(&models.ServiceAssignment{}).
		Joins("JOIN service_types s ON s.id = service_assignments.service_type_id").
		Joins("JOIN staff_accounts a ON a.id = service_assignments.staff_account_id").
		Where("a.department_id IS DISTINCT FROM s.department_id").Count(&mismatched)
	if mismatched != 0 {
		t.Errorf("%d phân công có cán bộ khác phòng ban với dịch vụ", mismatched)
	}

	var apps []models.Application
	db.Find(&apps)
	for _, a := range apps {
		var data map[string]any
		if err := json.Unmarshal(a.FormData, &data); err != nil {
			t.Fatalf("form_data của %s: %v", a.Code, err)
		}
		for _, f := range fieldsByService[a.ServiceTypeID] {
			_, has := data[f.Key]
			switch {
			case f.Type == formschema.TypeFile && has:
				t.Errorf("hồ sơ %s: form_data chứa trường file %s", a.Code, f.Key)
			case f.Type != formschema.TypeFile && f.IsActive() && f.Required && !has:
				t.Errorf("hồ sơ %s: thiếu trường bắt buộc %s", a.Code, f.Key)
			case !f.IsActive() && has:
				t.Errorf("hồ sơ %s: khai trường đã tắt %s", a.Code, f.Key)
			}
			delete(data, f.Key)
		}
		if len(data) > 0 {
			t.Errorf("hồ sơ %s: form_data có trường lạ %v", a.Code, data)
		}
	}
}
