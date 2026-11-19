package services_test

import (
	"testing"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// sessionStack là bộ dịch vụ phiên dùng khóa Ed25519 sinh trong process (testutil.JWT) và Redis của bl.
type sessionStack struct {
	sessions *services.RefreshSessionService
	revoker  *services.AccountSessionRevoker
	jwt      *auth.JWT
}

// newSessionStack dựng RefreshSessionService + AccountSessionRevoker thật trên db; bl vừa là blacklist vừa là nơi ghi
// mốc thu hồi theo tài khoản (Redis).
func newSessionStack(t *testing.T, db *gorm.DB, bl *auth.RedisBlacklist, activity services.ActivityRecorder) sessionStack {
	t.Helper()
	jwt := testutil.JWT(t, auth.DefaultAccessTTL)
	tokens := repository.NewRefreshTokenRepository(db)
	revoker := services.NewAccountSessionRevoker(tokens, repository.NewOutboxRepository(db), bl, jwt.TTL())
	sessions, err := services.NewRefreshSessionService(services.RefreshSessionDeps{
		Tokens: tokens, Citizens: repository.NewCitizenRepository(db), Staff: repository.NewStaffAccountRepository(db),
		JWT: jwt, Blacklist: bl, Revoker: revoker, Activity: activity,
		RefreshTTL: auth.DefaultRefreshTTL, FamilyMaxAge: auth.DefaultRefreshFamilyAge,
	})
	if err != nil {
		t.Fatal(err)
	}
	return sessionStack{sessions: sessions, revoker: revoker, jwt: jwt}
}

// newTestRevoker là AccountSessionRevoker không ghi mốc lên Redis, cho test service quản lý tài khoản không cần Redis.
func newTestRevoker(db *gorm.DB) *services.AccountSessionRevoker {
	return services.NewAccountSessionRevoker(repository.NewRefreshTokenRepository(db), repository.NewOutboxRepository(db), nil, auth.DefaultAccessTTL)
}
