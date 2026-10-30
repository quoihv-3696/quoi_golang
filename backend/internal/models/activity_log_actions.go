package models

// Action của activity log có dạng entity.verb. Phase nào thêm thao tác thì thêm hằng và nhãn vào đây:
// GET /api/admin/activity-logs/actions trả đúng danh mục này cho bộ lọc và nhãn trên UI.
const (
	ActionAuthLogin             = "auth.login"
	ActionAuthLoginFailed       = "auth.login_failed"
	ActionAuthLogout            = "auth.logout"
	ActionAuthPasswordChange    = "auth.password_change"
	ActionActivityLogPurge      = "activity_log.purge"
	ActionDepartmentCreate      = "department.create"
	ActionDepartmentUpdate      = "department.update"
	ActionDepartmentDelete      = "department.delete"
	ActionStaffAssign           = "staff.assign"
	ActionStaffUnassign         = "staff.unassign"
	ActionServiceCategoryCreate = "service_category.create"
	ActionServiceCategoryUpdate = "service_category.update"
	ActionServiceCategoryDelete = "service_category.delete"
	ActionServiceTypeCreate     = "service_type.create"
	ActionServiceTypeUpdate     = "service_type.update"
	ActionServiceTypeDelete     = "service_type.delete"
	ActionServiceAssign         = "service.assign"
	ActionServiceUnassign       = "service.unassign"
)

// Loại đối tượng (entity_type) của activity log: tên bảng ở số ít.
const (
	EntityCitizen         = "citizen"
	EntityStaffAccount    = "staff_account"
	EntityDepartment      = "department"
	EntityServiceCategory = "service_category"
	EntityServiceType     = "service_type"
)

// ActivityAction là một action kèm nhãn tiếng Việt hiển thị trên UI.
type ActivityAction struct {
	Code  string
	Label string
}

// ActivityActions trả danh mục action theo thứ tự hiển thị (bản sao mới mỗi lần gọi).
func ActivityActions() []ActivityAction {
	return []ActivityAction{
		{ActionAuthLogin, "Đăng nhập"},
		{ActionAuthLoginFailed, "Đăng nhập thất bại"},
		{ActionAuthLogout, "Đăng xuất"},
		{ActionAuthPasswordChange, "Đổi mật khẩu"},
		{ActionActivityLogPurge, "Xóa nhật ký cũ"},
		{ActionDepartmentCreate, "Tạo phòng ban"},
		{ActionDepartmentUpdate, "Sửa phòng ban"},
		{ActionDepartmentDelete, "Xóa phòng ban"},
		{ActionStaffAssign, "Thêm cán bộ vào phòng ban"},
		{ActionStaffUnassign, "Gỡ cán bộ khỏi phòng ban"},
		{ActionServiceCategoryCreate, "Tạo nhóm dịch vụ"},
		{ActionServiceCategoryUpdate, "Sửa nhóm dịch vụ"},
		{ActionServiceCategoryDelete, "Xóa nhóm dịch vụ"},
		{ActionServiceTypeCreate, "Tạo dịch vụ"},
		{ActionServiceTypeUpdate, "Sửa dịch vụ"},
		{ActionServiceTypeDelete, "Xóa dịch vụ"},
		{ActionServiceAssign, "Gán cán bộ phụ trách dịch vụ"},
		{ActionServiceUnassign, "Bỏ cán bộ phụ trách dịch vụ"},
	}
}
