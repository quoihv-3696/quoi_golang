package testutil

import (
	"crypto/ed25519"
	"sync"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
)

var (
	jwtKeyOnce sync.Once
	jwtKey     ed25519.PrivateKey
	jwtKeyErr  error
)

// JWTKey là khóa Ed25519 sinh một lần cho mỗi process test: test không cần secret cấu hình sẵn nên CI chạy được mà
// không có biến môi trường nào, và không có khóa nào nằm trong repo.
func JWTKey(t testing.TB) ed25519.PrivateKey {
	t.Helper()
	jwtKeyOnce.Do(func() { jwtKey, _, jwtKeyErr = auth.GenerateKeyPair() })
	if jwtKeyErr != nil {
		t.Fatal(jwtKeyErr)
	}
	return jwtKey
}

// JWT dựng bộ ký token với khóa test và thời hạn access token ttl.
func JWT(t testing.TB, ttl time.Duration) *auth.JWT {
	t.Helper()
	j, err := auth.NewJWT(JWTKey(t), ttl)
	if err != nil {
		t.Fatal(err)
	}
	return j
}
