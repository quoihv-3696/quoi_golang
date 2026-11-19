package services

import (
	"context"
	"fmt"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/events"
)

// addSessionsRevoked ghi event account.sessions_revoked; cutoff là giá trị đã ghi (hoặc sẽ ghi) lên Redis.
func addSessionsRevoked(ctx context.Context, outbox *repository.OutboxRepository, typ auth.TokenType, id uint, cutoff int64) error {
	kind := events.RecipientCitizen
	if typ == auth.TokenStaff {
		kind = events.RecipientStaff
	}
	payload := events.AccountSessionsRevoked{AccountType: string(typ), AccountID: int64(id), CutoffPWV: cutoff,
		Recipients: []events.Recipient{{Kind: kind, ID: int64(id)}}}
	return addOutboxEvent(ctx, outbox, "account", fmt.Sprintf("%s:%d", typ, id), events.TypeAccountSessionsRevoked,
		events.AccountSessionsRevokedVersion, payload)
}
