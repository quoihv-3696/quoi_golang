package authcontract

import "fmt"

// Key Redis thu hồi token, do API ghi và bên kiểm token đọc:
//   - auth:revoked:<jti>: token đã đăng xuất, sống tới khi token hết hạn.
//   - auth:revoked-acct:<typ>:<id>: mốc thu hồi theo tài khoản (micro giây Unix); token có pwv nhỏ hơn mốc bị chặn.
const (
	revokedTokenKeyPrefix   = "auth:revoked:"
	revokedAccountKeyPrefix = "auth:revoked-acct:"
)

// RevokedTokenKey là key đánh dấu token jti đã đăng xuất.
func RevokedTokenKey(jti string) string { return revokedTokenKeyPrefix + jti }

// RevokedAccountKey là key giữ mốc thu hồi mọi token của một tài khoản.
func RevokedAccountKey(typ TokenType, id uint) string {
	return fmt.Sprintf("%s%s:%d", revokedAccountKeyPrefix, typ, id)
}
