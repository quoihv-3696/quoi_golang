package dto

// Giới hạn import CSV: file, số dòng dữ liệu và số lỗi trả về cho client.
const (
	MaxImportBytes  = 5 << 20
	MaxImportRows   = 5000
	MaxImportErrors = 100
)

// Tên đối tượng (segment :entity của /admin/import/:entity) và tên file export /admin/export/<entity>.csv.
const (
	EntityCitizens     = "citizens"
	EntityStaff        = "staff"
	EntityDepartments  = "departments"
	EntityServiceTypes = "service-types"
)

// ImportEntities là các đối tượng import / export được, theo thứ tự nên nhập (phòng ban trước cán bộ).
var ImportEntities = []string{EntityCitizens, EntityDepartments, EntityStaff, EntityServiceTypes}

// IsImportEntity cho biết name có phải đối tượng import / export hợp lệ không.
func IsImportEntity(name string) bool {
	for _, e := range ImportEntities {
		if e == name {
			return true
		}
	}
	return false
}

// ImportResultResponse là kết quả import thành công: số bản ghi đã tạo (import tất cả hoặc không gì cả).
type ImportResultResponse struct {
	Imported int `json:"imported" example:"120"`
}
