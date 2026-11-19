package events

// AccountSessionsRevokedVersion là version payload của TypeAccountSessionsRevoked.
const AccountSessionsRevokedVersion = 1

// AccountSessionsRevoked là payload của event account.sessions_revoked: mọi phiên của tài khoản bị thu hồi.
// AccountType là "citizen" hoặc "staff"; CutoffPWV là mốc (micro giây Unix) trùng giá trị đã ghi lên Redis: token có
// pwv nhỏ hơn mốc không còn hợp lệ.
type AccountSessionsRevoked struct {
	AccountType string      `json:"account_type"`
	AccountID   int64       `json:"account_id"`
	CutoffPWV   int64       `json:"cutoff_pwv"`
	Recipients  []Recipient `json:"recipients"`
}
