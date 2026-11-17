package repository_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func newRefreshRow(t *testing.T, family string, typ models.ActorType, accountID uint, created time.Time) *models.RefreshToken {
	t.Helper()
	_, hash, err := auth.NewRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	return &models.RefreshToken{TokenHash: hash, FamilyID: family, AccountType: typ, AccountID: accountID,
		CreatedAt: created, ExpiresAt: created.Add(time.Hour), FamilyExpiresAt: created.Add(24 * time.Hour)}
}

func TestRefreshTokenRepository_InsertFindAndRotate(t *testing.T) {
	repo := repository.NewRefreshTokenRepository(testutil.DB(t))
	ctx := context.Background()
	now := time.Now().Truncate(time.Microsecond)
	family := mustFamily(t)
	parent, child := newRefreshRow(t, family, models.ActorCitizen, 1, now), newRefreshRow(t, family, models.ActorCitizen, 1, now)
	for _, row := range []*models.RefreshToken{parent, child} {
		if err := repo.Insert(ctx, row); err != nil || row.ID == 0 {
			t.Fatalf("Insert: id = %d, err = %v", row.ID, err)
		}
	}
	if _, err := repo.FindForUpdate(ctx, []byte("khong-co")); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("hash lạ: err = %v, muốn ErrNotFound", err)
	}
	// FindForUpdate phải chạy trong transaction mới khóa được dòng; ngoài transaction vẫn đọc đúng.
	err := repo.Transaction(ctx, func(tx *repository.RefreshTokenRepository) error {
		got, err := tx.FindForUpdate(ctx, parent.TokenHash)
		if err != nil || got.ID != parent.ID || got.FamilyID != family {
			t.Errorf("FindForUpdate = %+v, %v", got, err)
		}
		return tx.MarkRotated(ctx, parent.ID, child.ID, now)
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := repo.FindForUpdate(ctx, parent.TokenHash)
	if err != nil || got.RotatedAt == nil || got.ReplacedBy == nil || *got.ReplacedBy != child.ID {
		t.Errorf("sau MarkRotated: %+v, %v", got, err)
	}
	if err := repo.MarkRotated(ctx, 999999, child.ID, now); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("MarkRotated dòng không có: err = %v, muốn ErrNotFound", err)
	}
}

func TestRefreshTokenRepository_RevokeFamilyAndAccountAreScoped(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewRefreshTokenRepository(db)
	ctx := context.Background()
	now := time.Now().Truncate(time.Microsecond)
	famA, famB := mustFamily(t), mustFamily(t)
	rows := map[string]*models.RefreshToken{
		"citizen1-A": newRefreshRow(t, famA, models.ActorCitizen, 1, now),
		"citizen1-B": newRefreshRow(t, famB, models.ActorCitizen, 1, now),
		"staff1":     newRefreshRow(t, mustFamily(t), models.ActorStaff, 1, now),
		"citizen2":   newRefreshRow(t, mustFamily(t), models.ActorCitizen, 2, now),
	}
	for _, row := range rows {
		testutil.RequireOK(t, db.Create(row))
	}
	revoked := func() map[string]bool {
		out := map[string]bool{}
		for name, row := range rows {
			var got models.RefreshToken
			testutil.RequireOK(t, db.First(&got, row.ID))
			out[name] = got.RevokedAt != nil
		}
		return out
	}

	if err := repo.RevokeFamily(ctx, famA, now); err != nil {
		t.Fatal(err)
	}
	if got := revoked(); !got["citizen1-A"] || got["citizen1-B"] || got["staff1"] || got["citizen2"] {
		t.Errorf("RevokeFamily chỉ được thu hồi family A: %v", got)
	}
	if err := repo.RevokeAccount(ctx, models.ActorCitizen, 1, now); err != nil {
		t.Fatal(err)
	}
	// Công dân #1 khác cán bộ #1 (hai bảng tài khoản đánh id riêng).
	if got := revoked(); !got["citizen1-B"] || got["staff1"] || got["citizen2"] {
		t.Errorf("RevokeAccount chỉ được thu hồi công dân #1: %v", got)
	}
}

func TestRefreshTokenRepository_PruneFamilyAndDeleteExpired(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewRefreshTokenRepository(db)
	ctx := context.Background()
	now := time.Now().Truncate(time.Microsecond)
	// newRefreshRow cho hạn = lúc tạo + 1h: tạo 48h trước là đã hết hạn, tạo 30 phút trước là còn hạn.
	old, recent := now.Add(-48*time.Hour), now.Add(-30*time.Minute)
	family, otherFamily := mustFamily(t), mustFamily(t)
	expiredRotated, aliveRotated := newRefreshRow(t, family, models.ActorCitizen, 1, old), newRefreshRow(t, family, models.ActorCitizen, 1, recent)
	current, otherExpired := newRefreshRow(t, family, models.ActorCitizen, 1, now), newRefreshRow(t, otherFamily, models.ActorCitizen, 1, old)
	// Token đã xoay hơn 1 ngày mà còn hạn vẫn phải giữ: chủ thật còn cookie của nó, trình lại là reuse.
	rotatedLongAgo := now.Add(-25 * time.Hour)
	expiredRotated.RotatedAt, aliveRotated.RotatedAt = &old, &rotatedLongAgo
	for _, row := range []*models.RefreshToken{expiredRotated, aliveRotated, current, otherExpired} {
		testutil.RequireOK(t, db.Create(row))
	}
	if err := repo.PruneFamily(ctx, family, now); err != nil {
		t.Fatal(err)
	}
	var ids []uint
	testutil.RequireOK(t, db.Model(&models.RefreshToken{}).Where("family_id IN ?", []string{family, otherFamily}).Order("id").Pluck("id", &ids))
	if want := []uint{aliveRotated.ID, current.ID, otherExpired.ID}; !slices.Equal(ids, want) {
		t.Errorf("sau PruneFamily còn %v, muốn %v (chỉ xóa token hết hạn của đúng family)", ids, want)
	}

	expired := newRefreshRow(t, mustFamily(t), models.ActorStaff, 7, old) // expires_at = old + 1h: đã hết hạn
	alive := newRefreshRow(t, mustFamily(t), models.ActorStaff, 7, now)
	other := newRefreshRow(t, mustFamily(t), models.ActorStaff, 8, old) // tài khoản khác: không đụng tới
	for _, row := range []*models.RefreshToken{expired, alive, other} {
		testutil.RequireOK(t, db.Create(row))
	}
	if err := repo.DeleteExpired(ctx, models.ActorStaff, 7, now); err != nil {
		t.Fatal(err)
	}
	var left int64
	testutil.RequireOK(t, db.Model(&models.RefreshToken{}).Where("id IN ?", []uint{expired.ID, alive.ID, other.ID}).Count(&left))
	if left != 2 {
		t.Errorf("DeleteExpired còn %d dòng, muốn 2 (chỉ xóa token hết hạn của cán bộ #7)", left)
	}
}

func mustFamily(t *testing.T) string {
	t.Helper()
	id, err := auth.NewFamilyID()
	if err != nil {
		t.Fatal(err)
	}
	return id
}
