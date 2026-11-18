package services_test

import (
	"context"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// Hai tab cùng hết hạn access token gửi cùng một cookie refresh: request tới sau thấy token vừa bị request kia xoay. Đó
// không phải token bị lộ: trả 409 refresh_superseded, không thu hồi family, không ghi auth.token_reuse, và token request
// thắng vừa nhận vẫn dùng được.
func TestRotate_ReplayRightAfterRotationIsSupersededNotReuse(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	now := time.Now().Truncate(time.Microsecond)
	services.SetRefreshSessionClock(f.sessions, func() time.Time { return now })
	_, token := loginCitizen(t, f)

	winner, err := f.sessions.Rotate(ctx, auth.TokenCitizen, token, nil)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Second)
	_, err = f.sessions.Rotate(ctx, auth.TokenCitizen, token, nil)
	if e := wantAppErr(t, err, 409); e.Code != apperr.CodeRefreshSuperseded {
		t.Errorf("code = %q, muốn %q", e.Code, apperr.CodeRefreshSuperseded)
	}
	if n := countReuse(t, f); n != 0 {
		t.Errorf("request song song không phải reuse, nhưng có %d dòng auth.token_reuse", n)
	}
	if _, err := f.sessions.Rotate(ctx, auth.TokenCitizen, winner.RefreshToken, nil); err != nil {
		t.Errorf("token của request thắng phải còn dùng được: %v", err)
	}
}

// Ranh giới cửa sổ 10 giây tính từ rotated_at của request thắng. Request thua lấy giờ trước khi chờ khóa dòng nên có thể
// sớm hơn rotated_at (-1s): vẫn là song song. Đúng 10 giây trở đi là reuse.
func TestRotate_ReuseGraceWindowBoundary(t *testing.T) {
	cases := []struct {
		after  time.Duration
		status int
	}{{-time.Second, 409}, {9 * time.Second, 409}, {10 * time.Second, 401}}
	for _, tc := range cases {
		t.Run(tc.after.String(), func(t *testing.T) {
			f := newFixture(t)
			ctx := context.Background()
			now := time.Now().Truncate(time.Microsecond)
			services.SetRefreshSessionClock(f.sessions, func() time.Time { return now })
			_, token := loginCitizen(t, f)
			if _, err := f.sessions.Rotate(ctx, auth.TokenCitizen, token, nil); err != nil {
				t.Fatal(err)
			}
			now = now.Add(tc.after)
			_, err := f.sessions.Rotate(ctx, auth.TokenCitizen, token, nil)
			wantAppErr(t, err, tc.status)
		})
	}
}

// Quá cửa sổ ngắn sau lần xoay thì trình lại token cũ là reuse thật: 401, thu hồi cả family, ghi auth.token_reuse.
func TestRotate_ReplayAfterGraceWindowIsReuse(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	now := time.Now().Truncate(time.Microsecond)
	services.SetRefreshSessionClock(f.sessions, func() time.Time { return now })
	_, token := loginCitizen(t, f)

	winner, err := f.sessions.Rotate(ctx, auth.TokenCitizen, token, nil)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Minute)
	_, err = f.sessions.Rotate(ctx, auth.TokenCitizen, token, nil)
	wantAppErr(t, err, 401)
	if n := countReuse(t, f); n != 1 {
		t.Errorf("trình lại token đã xoay 1 phút trước phải ghi auth.token_reuse, có %d dòng", n)
	}
	_, err = f.sessions.Rotate(ctx, auth.TokenCitizen, winner.RefreshToken, nil)
	wantAppErr(t, err, 401) // cả family đã bị thu hồi
}
