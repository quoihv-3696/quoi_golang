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

// countReuse đếm số dòng activity auth.token_reuse đã ghi.
func countReuse(t *testing.T, f fixture) int64 {
	t.Helper()
	var n int64
	if err := f.db.Model(&models.ActivityLog{}).Where("action = ?", models.ActionAuthTokenReuse).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// Chủ tài khoản nghỉ vài ngày; trong lúc đó kẻ lấy được refresh token đã xoay nó (và xoay tiếp sau hơn 1 ngày). Chủ thật
// quay lại trình token cũ (cookie còn hạn) thì phải bị nhận ra là reuse: thu hồi cả family, kể cả token kẻ tấn công đang
// giữ. Token đã xoay chỉ được dọn khi chính nó hết hạn, không phải sau 1 ngày.
func TestRotate_DetectsReuseAfterOwnerIdlesForDays(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	now := time.Now().Truncate(time.Microsecond)
	services.SetRefreshSessionClock(f.sessions, func() time.Time { return now })
	_, stolen := loginCitizen(t, f)

	attacker := stolen
	for range 2 { // kẻ tấn công xoay hai lần, cách nhau 25 giờ
		now = now.Add(25 * time.Hour)
		sess, err := f.sessions.Rotate(ctx, auth.TokenCitizen, attacker, nil)
		if err != nil {
			t.Fatal(err)
		}
		attacker = sess.RefreshToken
	}

	now = now.Add(time.Hour) // chủ thật quay lại sau ~2 ngày, token gốc vẫn còn hạn 7 ngày
	_, err := f.sessions.Rotate(ctx, auth.TokenCitizen, stolen, nil)
	wantAppErr(t, err, 401)
	if n := countReuse(t, f); n != 1 {
		t.Errorf("trình lại token đã xoay sau 2 ngày phải ghi auth.token_reuse, có %d dòng", n)
	}
	_, err = f.sessions.Rotate(ctx, auth.TokenCitizen, attacker, nil)
	wantAppErr(t, err, 401) // family đã bị thu hồi: kẻ tấn công mất phiên
}

// Mỗi lần xoay chỉ dọn token đã hết hạn của family (cookie phía client cũng hết hạn cùng lúc nên không ai trình lại được).
// Xoay ở ngày 3, 6, 9 (hạn mỗi token 7 ngày): token gốc (hết hạn ngày 7) bị dọn; token xoay ở ngày 6 (đã 3 ngày, hết hạn
// ngày 10) và ngày 9 còn, cùng token hiện hành.
func TestRotate_PrunesOnlyExpiredTokens(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	now := time.Now().Truncate(time.Microsecond)
	services.SetRefreshSessionClock(f.sessions, func() time.Time { return now })
	citizen, token := loginCitizen(t, f)

	tokens := []string{token}
	for range 3 {
		now = now.Add(3 * 24 * time.Hour)
		sess, err := f.sessions.Rotate(ctx, auth.TokenCitizen, tokens[len(tokens)-1], nil)
		if err != nil {
			t.Fatalf("xoay lần %d: %v", len(tokens), err)
		}
		tokens = append(tokens, sess.RefreshToken)
	}

	var rows []models.RefreshToken
	if err := f.db.Where("account_id = ?", citizen.ID).Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("family còn %d dòng, muốn 3 (hai token đã xoay còn hạn + token hiện hành): %+v", len(rows), rows)
	}
	for _, row := range rows {
		if !now.Before(row.ExpiresAt) {
			t.Errorf("token hết hạn lúc %v vẫn chưa bị dọn", row.ExpiresAt)
		}
	}
	if rows[2].RotatedAt != nil || rows[1].ReplacedBy == nil || *rows[1].ReplacedBy != rows[2].ID {
		t.Errorf("dòng cuối phải là token hiện hành và dòng trước trỏ replaced_by tới nó: %+v", rows)
	}

	// Token đã hết hạn và bị dọn: chỉ là "không có" (401), không phải reuse.
	_, err := f.sessions.Rotate(ctx, auth.TokenCitizen, tokens[0], nil)
	wantAppErr(t, err, 401)
	if n := countReuse(t, f); n != 0 {
		t.Errorf("token đã hết hạn bị dọn không được tính là reuse: %d dòng auth.token_reuse", n)
	}
	// Token đã xoay từ 3 ngày trước nhưng còn hạn vẫn nhận ra được là reuse.
	_, err = f.sessions.Rotate(ctx, auth.TokenCitizen, tokens[1], nil)
	wantAppErr(t, err, 401)
	if n := countReuse(t, f); n != 1 {
		t.Errorf("trình lại token đã xoay còn hạn phải ghi auth.token_reuse, có %d dòng", n)
	}
}

// Client ngắt kết nối giữa lúc đăng xuất (đóng tab, mạng chập chờn) thì context của request bị hủy; thu hồi family vẫn phải
// chạy xong, nếu không refresh token đã lộ vẫn dùng được dù người dùng tưởng đã đăng xuất.
func TestLogout_RevokesFamilyWhenClientDisconnects(t *testing.T) {
	f := newFixture(t)
	_, token := loginCitizen(t, f)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	f.sessions.Logout(ctx, auth.TokenCitizen, "", token)
	_, err := f.sessions.Rotate(context.Background(), auth.TokenCitizen, token, nil)
	wantAppErr(t, err, 401)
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
		sess, err := f.sessions.Rotate(ctx, auth.TokenCitizen, token, nil)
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
	_, err := f.sessions.Rotate(ctx, auth.TokenCitizen, token, nil)
	wantAppErr(t, err, 401)
}

func TestRotate_RejectsEmptyAndWrongAudienceToken(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	_, token := loginCitizen(t, f)
	_, err := f.sessions.Rotate(ctx, auth.TokenCitizen, "", nil)
	wantAppErr(t, err, 401)
	_, err = f.sessions.Rotate(ctx, auth.TokenStaff, token, nil)
	wantAppErr(t, err, 401)
	if _, err := f.sessions.Rotate(ctx, auth.TokenCitizen, token, nil); err != nil {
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
	_, err := f.sessions.Rotate(ctx, auth.TokenCitizen, token, nil)
	wantAppErr(t, err, 503)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("lỗi gốc phải còn trong chuỗi: %v", err)
	}
}
