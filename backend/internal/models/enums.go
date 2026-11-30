package models

// StaffRole là vai trò của tài khoản cán bộ.
type StaffRole string

const (
	RoleStaff      StaffRole = "staff"
	RoleManager    StaffRole = "manager"
	RoleSuperAdmin StaffRole = "super_admin"
)

// AccountStatus dùng chung cho tài khoản công dân và tài khoản cán bộ.
type AccountStatus string

const (
	AccountActive AccountStatus = "active"
	AccountLocked AccountStatus = "locked"
)

type Gender string

const (
	GenderMale   Gender = "male"
	GenderFemale Gender = "female"
	GenderOther  Gender = "other"
)

// StatusCode là mã trạng thái hồ sơ, khóa chính của bảng application_statuses.
type StatusCode string

const (
	StatusReceived           StatusCode = "received"
	StatusProcessing         StatusCode = "processing"
	StatusSupplementRequired StatusCode = "supplement_required"
	StatusApproved           StatusCode = "approved"
	StatusRejected           StatusCode = "rejected"
)

type DocumentKind string

const (
	DocumentSubmission DocumentKind = "submission"
	DocumentSupplement DocumentKind = "supplement"
	DocumentResponse   DocumentKind = "response"
)

// HistoryAction là thao tác được ghi vào lịch sử hồ sơ.
type HistoryAction string

const (
	ActionSubmit            HistoryAction = "submit"
	ActionForward           HistoryAction = "forward"
	ActionRequestSupplement HistoryAction = "request_supplement"
	ActionSupplement        HistoryAction = "supplement"
	ActionApprove           HistoryAction = "approve"
	ActionReject            HistoryAction = "reject"
	ActionReturnResult      HistoryAction = "return_result"
	ActionUploadResponse    HistoryAction = "upload_response"
)

type NotificationType string

const (
	NotificationReceived           NotificationType = "received"
	NotificationSupplementRequired NotificationType = "supplement_required"
	NotificationApproved           NotificationType = "approved"
	NotificationRejected           NotificationType = "rejected"
)

// ActorType cho biết người thao tác trong activity log là công dân hay cán bộ.
type ActorType string

const (
	ActorCitizen ActorType = "citizen"
	ActorStaff   ActorType = "staff"
)

// ChatThreadKind là loại thread chat nội bộ: 1-1 giữa hai cán bộ hoặc một thread cho mỗi hồ sơ.
type ChatThreadKind string

const (
	ChatThreadDirect      ChatThreadKind = "direct"
	ChatThreadApplication ChatThreadKind = "application"
)
