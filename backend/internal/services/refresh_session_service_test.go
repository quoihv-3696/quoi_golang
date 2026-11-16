package services_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// loginCitizen đăng ký + đăng nhập công dân mẫu bằng đồng hồ hiện hành của fixture.
func loginCitizen(t *testing.T, f fixture) (*models.Citizen, string) {
	t.Helper()
	ctx := context.Background()
	if _, err := f.svc.Register(ctx, validRegister()); err != nil {
		t.Fatal(err)
	}
	res, err := f.svc.Login(ctx, dto.LoginCitizenRequest{CitizenIDNumber: "001090000123", Password: "mat-khau-manh"}, testIP)
	if err != nil {
		t.Fatal(err)
	}
	return res.Citizen, res.RefreshToken
}

// Mỗi lần xoay dọn token đã xoay / thu hồi cũ hơn 1 ngày của family: sau 5 lần xoay (cách nhau > 1 ngày) chỉ còn token
// hiện hành và token vừa xoay (< 1 ngày); token đã bị dọn trình lại thì chỉ là "không có" (401), không phải reuse.
func TestRotate_PrunesOldRotatedTokens(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	now := time.Now().Truncate(time.Microsecond)
	services.SetRefreshSessionClock(f.sessions, func() time.Time { return now })
	citizen, token := loginCitizen(t, f)

	tokens := []string{token}
	for range 5 {
		now = now.Add(25 * time.Hour)
		sess, err := f.sessions.Rotate(ctx, auth.TokenCitizen, tokens[len(tokens)-1])
		if err != nil {
			t.Fatalf("xoay lần %d: %v", len(tokens), err)
		}
		tokens = append(tokens, sess.RefreshToken)
	}

	var rows []models.RefreshToken
	if err := f.db.Where("account_id = ?", citizen.ID).Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("family còn %d dòng, muốn 2 (token hiện hành + token vừa xoay < 1 ngày): %+v", len(rows), rows)
	}
	for _, row := range rows {
		if row.RotatedAt != nil && now.Sub(*row.RotatedAt) >= 24*time.Hour {
			t.Errorf("token đã xoay %v trước vẫn chưa bị dọn", now.Sub(*row.RotatedAt))
		}
	}
	if rows[1].RotatedAt != nil || rows[0].ReplacedBy == nil || *rows[0].ReplacedBy != rows[1].ID {
		t.Errorf("dòng cuối phải là token hiện hành và dòng trước trỏ replaced_by tới nó: %+v", rows)
	}

	// Token đã bị dọn: không còn dấu vết để nhận ra reuse, chỉ 401.
	_, err := f.sessions.Rotate(ctx, auth.TokenCitizen, tokens[0])
	wantAppErr(t, err, 401)
	var reuse int64
	f.db.Model(&models.ActivityLog{}).Where("action = ?", models.ActionAuthTokenReuse).Count(&reuse)
	if reuse != 0 {
		t.Errorf("token đã bị dọn không được tính là reuse: %d dòng auth.token_reuse", reuse)
	}
	// Token vừa xoay (còn trong cửa sổ 1 ngày) vẫn nhận ra được là reuse.
	_, err = f.sessions.Rotate(ctx, auth.TokenCitizen, tokens[len(tokens)-2])
	wantAppErr(t, err, 401)
	f.db.Model(&models.ActivityLog{}).Where("action = ?", models.ActionAuthTokenReuse).Count(&reuse)
	if reuse != 1 {
		t.Errorf("trình lại token vừa xoay phải ghi auth.token_reuse, có %d dòng", reuse)
	}
}

// Chuỗi xoay không sống quá REFRESH_FAMILY_MAX_AGE: token con bị cắt hạn đúng bằng family_expires_at, tới mốc đó thì 401.
func TestRotate_FamilyMaxAgeCapsAndEnds(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	start := time.Now().Truncate(time.Microsecond)
	now := start
	services.SetRefreshSessionClock(f.sessions, func() time.Time { return now })
	_, token := loginCitizen(t, f)
	familyEnd := start.Add(auth.DefaultRefreshFamilyAge)

	var last *services.Session
	for range 4 { // ngày 6, 12, 18, 24: mỗi lần cách nhau < hạn refresh token (7 ngày)
		now = now.Add(6 * 24 * time.Hour)
		sess, err := f.sessions.Rotate(ctx, auth.TokenCitizen, token)
		if err != nil {
			t.Fatalf("xoay tại %v: %v", now.Sub(start), err)
		}
		token, last = sess.RefreshToken, sess
	}
	// Ngày 24 + 7 ngày vượt ngày 30: hạn token con bị cắt về hạn tối đa của family.
	if !last.RefreshExpiresAt.Equal(familyEnd) {
		t.Errorf("hạn token con = %v, muốn bị cắt về hạn family %v", last.RefreshExpiresAt, familyEnd)
	}
	now = familyEnd // đúng mốc hết hạn family
	_, err := f.sessions.Rotate(ctx, auth.TokenCitizen, token)
	wantAppErr(t, err, 401)
}

func TestRotate_RejectsEmptyAndWrongAudienceToken(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	_, token := loginCitizen(t, f)
	_, err := f.sessions.Rotate(ctx, auth.TokenCitizen, "")
	wantAppErr(t, err, 401)
	_, err = f.sessions.Rotate(ctx, auth.TokenStaff, token)
	wantAppErr(t, err, 401)
	if _, err := f.sessions.Rotate(ctx, auth.TokenCitizen, token); err != nil {
		t.Errorf("token công dân thử nhầm ở nhóm cán bộ không được làm hỏng token: %v", err)
	}
}

// Lỗi hạ tầng (ở đây: context đã hủy nên không mở được transaction) phải là 503 để handler giữ cookie cho client thử
// lại, không phải 500 thô.
func TestRotate_InfrastructureErrorIs503(t *testing.T) {
	f := newFixture(t)
	_, token := loginCitizen(t, f)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := f.sessions.Rotate(ctx, auth.TokenCitizen, token)
	wantAppErr(t, err, 503)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("lỗi gốc phải còn trong chuỗi: %v", err)
	}
}
