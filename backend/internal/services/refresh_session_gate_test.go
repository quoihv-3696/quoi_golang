package services_test

import (
	"context"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// familyGate ghi lại family mỗi lần được hỏi và chặn khi block = true.
type familyGate struct {
	seen  []string
	block bool
}

func (g *familyGate) gate(familyID string) error {
	g.seen = append(g.seen, familyID)
	if g.block {
		return apperr.TooManyRequests("chậm lại", time.Second)
	}
	return nil
}

// Gate chỉ được hỏi trước lần xoay thật, với cùng family qua mọi lần xoay (token đổi, family không đổi); trình lại
// trong cửa sổ ân hạn (409) không xoay nên không tính. Gate chặn thì trả nguyên lỗi của gate và KHÔNG xoay: token vẫn
// dùng được khi gate mở lại.
func TestRotate_GateCountsRotationsPerFamily(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	_, token := loginCitizen(t, f)
	g := &familyGate{}

	first, err := f.sessions.Rotate(ctx, auth.TokenCitizen, token, g.gate)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.sessions.Rotate(ctx, auth.TokenCitizen, token, g.gate) // tab thứ hai, trong cửa sổ
	wantAppErr(t, err, 409)
	if len(g.seen) != 1 {
		t.Errorf("gate hỏi %d lần sau một lần xoay + một lần 409; muốn 1 (409 không tính)", len(g.seen))
	}
	g.block = true
	_, err = f.sessions.Rotate(ctx, auth.TokenCitizen, first.RefreshToken, g.gate)
	wantAppErr(t, err, 429)

	var family string
	if err := f.db.Model(&models.RefreshToken{}).Where("token_hash = ?", auth.HashRefresh(token)).
		Pluck("family_id", &family).Error; err != nil {
		t.Fatal(err)
	}
	if len(g.seen) != 2 || g.seen[0] != family || g.seen[1] != family {
		t.Errorf("gate thấy %v; muốn 2 lần family %s", g.seen, family)
	}
	g.block = false
	if _, err := f.sessions.Rotate(ctx, auth.TokenCitizen, first.RefreshToken, g.gate); err != nil {
		t.Errorf("token bị gate chặn phải chưa xoay, dùng lại được: %v", err)
	}
}

// Trình lại token đã xoay quá cửa sổ ân hạn là reuse: luôn thu hồi family và ghi auth.token_reuse kể cả khi family đang
// bị rate limit (429 không được che việc phát hiện token bị lộ). Token rác không có family nên không hỏi gate.
func TestRotate_ReuseDetectedEvenWhenGateBlocks(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	now := time.Now().Truncate(time.Microsecond)
	services.SetRefreshSessionClock(f.sessions, func() time.Time { return now })
	_, token := loginCitizen(t, f)
	if _, err := f.sessions.Rotate(ctx, auth.TokenCitizen, token, nil); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Minute)
	g := &familyGate{block: true}

	_, err := f.sessions.Rotate(ctx, auth.TokenCitizen, token, g.gate)
	wantAppErr(t, err, 401)
	if n := countReuse(t, f); n != 1 || len(g.seen) != 0 {
		t.Errorf("auth.token_reuse = %d, gate hỏi %d lần; muốn 1 và 0", n, len(g.seen))
	}
	_, err = f.sessions.Rotate(ctx, auth.TokenCitizen, "khong-phai-token", g.gate)
	wantAppErr(t, err, 401)
	if len(g.seen) != 0 {
		t.Errorf("token rác vẫn hỏi gate %v; muốn không", g.seen)
	}
}
