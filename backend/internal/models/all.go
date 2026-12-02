// Package models là struct GORM để đọc / ghi dữ liệu. Schema (cột, index, ràng buộc) nằm trong
// backend/migrations: tag gorm ở đây chỉ giữ phần GORM dùng lúc chạy (khóa chính, giá trị mặc định).
package models

// All liệt kê mọi model; test so khớp cột của từng model với bảng do migration tạo.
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
		&RefreshToken{},
		&OutboxEvent{},
		&ChatThread{},
		&ChatParticipant{},
		&ChatMessage{},
		&DigestRun{},
	}
}
