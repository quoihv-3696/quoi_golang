package models

// All liệt kê mọi model theo thứ tự phụ thuộc, dùng cho AutoMigrate.
func All() []any {
	return []any{
		&ApplicationStatus{},
		&ServiceCategory{},
		&Department{},
		&StaffAccount{},
		&Citizen{},
		&ServiceType{},
		&ServiceAssignment{},
		&Application{},
		&ApplicationDocument{},
		&ApplicationHistory{},
		&Notification{},
		&ActivityLog{},
	}
}
