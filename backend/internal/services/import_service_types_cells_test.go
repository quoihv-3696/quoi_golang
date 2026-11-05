package services_test

import (
	"fmt"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// Ô số trống đọc là 0 rồi validator quyết: thời hạn xử lý trống bị báo như giá trị 0 (không phải "không phải số"),
// lệ phí trống là 0 nên hợp lệ.
func TestImportServiceTypes_EmptyNumberCells(t *testing.T) {
	f := newImportFixture(t)
	refs := newServiceRefs(t, f)
	_, err := f.run(dto.EntityServiceTypes, serviceHeader+
		fmt.Sprintf("A1,Dịch vụ 1,%s,%s,,0,,\n", refs.category, refs.dept)+
		fmt.Sprintf("A2,Dịch vụ 2,%s,%s,,,,\n", refs.category, refs.dept))
	rows := wantImportRows(t, err, 2)
	wantRowError(t, rows, 2, "processing_time_days", "1 đến 365")
	wantRowError(t, rows, 3, "processing_time_days", "1 đến 365")
	for _, r := range rows {
		if r.Column == "fee" {
			t.Errorf("lệ phí trống là 0, không được báo lỗi: %+v", r)
		}
	}
	if countRows(t, f.db, &models.ServiceType{}) != 0 {
		t.Error("không được tạo dịch vụ nào khi file có lỗi")
	}

	n, err := f.run(dto.EntityServiceTypes, serviceHeader+fmt.Sprintf("A3,Dịch vụ 3,%s,%s,5,,,\n", refs.category, refs.dept))
	if err != nil || n != 1 {
		t.Fatalf("Import = %d, %v; muốn 1, nil (lệ phí trống = 0)", n, err)
	}
	var got models.ServiceType
	f.db.Where("code = ?", "A3").Take(&got)
	if got.Fee != 0 || got.ProcessingTimeDays != 5 {
		t.Errorf("service = %+v", got)
	}
}
