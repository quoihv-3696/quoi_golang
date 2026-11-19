package services_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// Redis lỗi khi ghi mốc: refresh token vẫn bị thu hồi trong DB, lỗi chỉ được ghi log ERROR (thao tác admin đã commit).
func TestAccountSessionRevoker_RedisDownStillRevokesAndLogsError(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	citizen, _ := loginCitizen(t, f)
	down := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 200 * time.Millisecond, MaxRetries: -1})
	t.Cleanup(func() { _ = down.Close() })
	revoker := services.NewAccountSessionRevoker(repository.NewRefreshTokenRepository(f.db), repository.NewOutboxRepository(f.db), auth.NewRedisBlacklist(down), time.Minute)

	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	revoker.RevokeAllNow(ctx, auth.TokenCitizen, citizen.ID)

	var active int64
	f.db.Model(&models.RefreshToken{}).Where("account_id = ? AND revoked_at IS NULL", citizen.ID).Count(&active)
	if active != 0 {
		t.Errorf("còn %d refresh token chưa thu hồi", active)
	}
	if out := logs.String(); !strings.Contains(out, `"level":"ERROR"`) || !strings.Contains(out, "connection refused") {
		t.Errorf("log = %q, muốn ERROR kèm lỗi Redis gốc", out)
	}
}
