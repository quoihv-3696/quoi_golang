package events

import "time"

// DigestCreatedVersion là version payload của TypeDigestCreated.
const DigestCreatedVersion = 1

// DigestMaxItems là số dòng tối đa trong một digest; Total vẫn đếm đủ (email ghi "và N hồ sơ khác").
const DigestMaxItems = 50

// DigestCreated là payload của event digest.created: bản tổng hợp hồ sơ tồn đọng buổi sáng cho MỘT manager (chỉ hồ sơ
// trong phạm vi của manager đó). Email đi qua psms.email (notification-service gửi tới Manager.Email); push chỉ mang
// total + stale_days tới Recipients (kind staff). RunDate là ngày theo giờ Việt Nam, dạng "2006-01-02".
type DigestCreated struct {
	RunDate        string        `json:"run_date"`
	StaleDays      int           `json:"stale_days"`
	Total          int           `json:"total"`
	Manager        DigestManager `json:"manager"`
	DepartmentName string        `json:"department_name"`
	// ListURL là link danh sách hồ sơ của trang quản trị, API dựng từ APP_BASE_URL (một nguồn route frontend).
	ListURL    string       `json:"list_url"`
	Items      []DigestItem `json:"items"`
	Recipients []Recipient  `json:"recipients"`
}

// DigestManager là manager nhận digest (địa chỉ email của tài khoản cán bộ).
type DigestManager struct {
	ID       int64  `json:"id"`
	Email    string `json:"email"`
	FullName string `json:"full_name"`
}

// DigestItem là một hồ sơ tồn đọng. LastActivityAt là lần thao tác cuối (history mới nhất, không có thì lúc nộp);
// DaysStale là số ngày tròn kể từ đó. AssigneeName rỗng = chưa giao ai. URL là link chi tiết hồ sơ trang quản trị.
type DigestItem struct {
	ApplicationID  int64     `json:"application_id"`
	Code           string    `json:"code"`
	ServiceName    string    `json:"service_name"`
	Status         string    `json:"status"`
	StatusName     string    `json:"status_name"`
	AssigneeName   string    `json:"assignee_name,omitempty"`
	LastActivityAt time.Time `json:"last_activity_at"`
	DaysStale      int       `json:"days_stale"`
	URL            string    `json:"url"`
}
