package dto

// Cột CSV dùng chung cho import và export (mã cột tiếng Anh, docs/database-erd.md). File import phải có đủ các cột của
// loại đó (giá trị được để trống theo luật của form tạo); file export ghi các cột này trước rồi mới tới cột chỉ đọc,
// nên file export import lại được (import bỏ qua cột lạ). Ngoại lệ bị từ chối khi import lại:
//   - file cán bộ: dòng super_admin (import chặn vai trò này) và cán bộ chưa có phòng ban (import bắt buộc
//     department_code). Cán bộ không trỏ tới phòng đã xóa vì xóa phòng gỡ hết thành viên;
//   - file dịch vụ: dịch vụ của phòng ban đã xóa (xóa phòng chỉ tắt dịch vụ) vẫn mang mã phòng cũ, import báo phòng ban
//     không tồn tại.
var (
	CitizenCSVColumns = []string{"citizen_id_number", "full_name", "date_of_birth", "gender", "phone", "email",
		"permanent_address", "address"}
	StaffCSVColumns       = []string{"email", "full_name", "phone", "address", "role", "department_code"}
	DepartmentCSVColumns  = []string{"code", "name", "address"}
	ServiceTypeCSVColumns = []string{"code", "name", "category_code", "department_code", "processing_time_days", "fee",
		"description", "requirements"}
)
