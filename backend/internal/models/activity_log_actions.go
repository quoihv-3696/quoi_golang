package models

// Action của activity log có dạng entity.verb. Phase nào thêm thao tác thì thêm hằng và nhãn vào đây:
// GET /api/admin/activity-logs/actions trả đúng danh mục này cho bộ lọc và nhãn trên UI.
const (
	ActionAuthLogin                    = "auth.login"
	ActionAuthLoginFailed              = "auth.login_failed"
	ActionAuthLogout                   = "auth.logout"
	ActionAuthPasswordChange           = "auth.password_change"
	ActionAuthTokenReuse               = "auth.token_reuse"
	ActionActivityLogPurge             = "activity_log.purge"
	ActionDepartmentCreate             = "department.create"
	ActionDepartmentUpdate             = "department.update"
	ActionDepartmentDelete             = "department.delete"
	ActionStaffAssign                  = "staff.assign"
	ActionStaffUnassign                = "staff.unassign"
	ActionServiceCategoryCreate        = "service_category.create"
	ActionServiceCategoryUpdate        = "service_category.update"
	ActionServiceCategoryDelete        = "service_category.delete"
	ActionServiceTypeCreate            = "service_type.create"
	ActionServiceTypeUpdate            = "service_type.update"
	ActionServiceTypeDelete            = "service_type.delete"
	ActionServiceAssign                = "service.assign"
	ActionServiceUnassign              = "service.unassign"
	ActionCitizenRegister              = "citizen.register"
	ActionCitizenCreate                = "citizen.create"
	ActionCitizenUpdate                = "citizen.update"
	ActionCitizenLock                  = "citizen.lock"
	ActionCitizenUnlock                = "citizen.unlock"
	ActionCitizenPasswordReset         = "citizen.password_reset"
	ActionCitizenDelete                = "citizen.delete"
	ActionStaffAccountCreate           = "staff_account.create"
	ActionStaffAccountUpdate           = "staff_account.update"
	ActionStaffAccountLock             = "staff_account.lock"
	ActionStaffAccountUnlock           = "staff_account.unlock"
	ActionStaffAccountReset            = "staff_account.password_reset"
	ActionStaffAccountDelete           = "staff_account.delete"
	ActionApplicationSubmit            = "application.submit"
	ActionApplicationSupplement        = "application.supplement"
	ActionApplicationDelete            = "application.delete"
	ActionApplicationForward           = "application.forward"
	ActionApplicationRequestSupplement = "application.request_supplement"
	ActionApplicationReject            = "application.reject"
	ActionApplicationApprove           = "application.approve"
	ActionApplicationReturnResult      = "application.return_result"
	ActionApplicationUploadResponse    = "application.upload_response"
	ActionCitizenNotifySettings        = "citizen.notification_settings"
	ActionCitizenExport                = "citizen.export"
	ActionCitizenImport                = "citizen.import"
	ActionStaffAccountExport           = "staff_account.export"
	ActionStaffAccountImport           = "staff_account.import"
	ActionDepartmentExport             = "department.export"
	ActionDepartmentImport             = "department.import"
	ActionServiceTypeExport            = "service_type.export"
	ActionServiceTypeImport            = "service_type.import"
	ActionApplicationExport            = "application.export"
)

// Loại đối tượng (entity_type) của activity log: tên bảng ở số ít.
const (
	EntityCitizen         = "citizen"
	EntityStaffAccount    = "staff_account"
	EntityDepartment      = "department"
	EntityServiceCategory = "service_category"
	EntityServiceType     = "service_type"
	EntityApplication     = "application"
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
		{ActionAuthTokenReuse, "Phát hiện dùng lại refresh token"},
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
		{ActionCitizenRegister, "Công dân tự đăng ký"},
		{ActionCitizenCreate, "Tạo tài khoản công dân"},
		{ActionCitizenUpdate, "Sửa tài khoản công dân"},
		{ActionCitizenLock, "Khóa tài khoản công dân"},
		{ActionCitizenUnlock, "Mở khóa tài khoản công dân"},
		{ActionCitizenPasswordReset, "Cấp lại mật khẩu công dân"},
		{ActionCitizenDelete, "Xóa tài khoản công dân"},
		{ActionStaffAccountCreate, "Tạo tài khoản cán bộ"},
		{ActionStaffAccountUpdate, "Sửa tài khoản cán bộ"},
		{ActionStaffAccountLock, "Khóa tài khoản cán bộ"},
		{ActionStaffAccountUnlock, "Mở khóa tài khoản cán bộ"},
		{ActionStaffAccountReset, "Cấp lại mật khẩu cán bộ"},
		{ActionStaffAccountDelete, "Xóa tài khoản cán bộ"},
		{ActionApplicationSubmit, "Nộp hồ sơ"},
		{ActionApplicationSupplement, "Nộp bổ sung hồ sơ"},
		{ActionApplicationDelete, "Xóa hồ sơ"},
		{ActionApplicationForward, "Chuyển hồ sơ"},
		{ActionApplicationRequestSupplement, "Yêu cầu bổ sung hồ sơ"},
		{ActionApplicationReject, "Từ chối hồ sơ"},
		{ActionApplicationApprove, "Duyệt hồ sơ"},
		{ActionApplicationReturnResult, "Trả kết quả hồ sơ"},
		{ActionApplicationUploadResponse, "Tải tài liệu phản hồi"},
		{ActionCitizenNotifySettings, "Đổi cài đặt email thông báo"},
		{ActionCitizenExport, "Xuất CSV công dân"},
		{ActionCitizenImport, "Nhập CSV công dân"},
		{ActionStaffAccountExport, "Xuất CSV cán bộ"},
		{ActionStaffAccountImport, "Nhập CSV cán bộ"},
		{ActionDepartmentExport, "Xuất CSV phòng ban"},
		{ActionDepartmentImport, "Nhập CSV phòng ban"},
		{ActionServiceTypeExport, "Xuất CSV dịch vụ"},
		{ActionServiceTypeImport, "Nhập CSV dịch vụ"},
		{ActionApplicationExport, "Xuất CSV hồ sơ"},
	}
}
