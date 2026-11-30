package realtime_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/awesome-academy/quoi_golang/events/authcontract"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/realtime"
)

func TestGateway_AuthOKThenCountReturnsToZero(t *testing.T) {
	r := startRig(t, nil)
	tok, _ := r.token(t, authcontract.TokenCitizen, 45, 0, time.Minute)
	conn := r.dial(t, testOrigin)
	sendAuth(t, conn, tok)
	msg := readJSON(t, conn)
	if msg["type"] != "auth_ok" {
		t.Fatalf("msg = %v", msg)
	}
	exp, err := time.Parse(time.RFC3339, msg["expires_at"].(string))
	if err != nil || exp.Location() != time.UTC || time.Until(exp) < 50*time.Second {
		t.Fatalf("expires_at = %v (%v); muốn RFC3339 UTC ~1 phút nữa", msg["expires_at"], err)
	}
	eventually(t, "hub có 1 socket", func() bool { return r.hub.Count() == 1 })
	_ = conn.Close(websocket.StatusNormalClosure, "")
	eventually(t, "hub về 0", func() bool { return r.hub.Count() == 0 })
}

func TestGateway_NoAuthTimesOut1008(t *testing.T) {
	r := startRig(t, func(o *realtime.Options) { o.AuthTimeout = 300 * time.Millisecond })
	conn := r.dial(t, testOrigin)
	start := time.Now()
	expectClose(t, conn, websocket.StatusPolicyViolation)
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("đóng sau %v; muốn ~300ms", d)
	}
}

func b64(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }

func TestGateway_RejectsBadAuth1008(t *testing.T) {
	r := startRig(t, nil)
	_, otherPriv, _ := ed25519.GenerateKey(rand.Reader)
	otherKey := &rig{priv: otherPriv}
	forged, _ := otherKey.token(t, authcontract.TokenStaff, 1, 0, time.Minute)
	exp := strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)
	payload := b64(`{"jti":"x","sub":"1","typ":"staff","exp":` + exp + `}`)
	for name, raw := range map[string]string{
		"token rác":       `{"type":"auth","token":"không-phải-jwt"}`,
		"khóa khác":       `{"type":"auth","token":"` + forged + `"}`,
		"alg HS256":       `{"type":"auth","token":"` + b64(`{"alg":"HS256","typ":"JWT"}`) + `.` + payload + `.` + b64("sig") + `"}`,
		"alg none":        `{"type":"auth","token":"` + b64(`{"alg":"none","typ":"JWT"}`) + `.` + payload + `."}`,
		"không phải JSON": `xin chào`,
		"sai type":        `{"type":"hello","token":"x"}`,
		"thiếu token":     `{"type":"auth"}`,
	} {
		t.Run(name, func(t *testing.T) {
			conn := r.dial(t, testOrigin)
			writeText(t, conn, []byte(raw))
			expectClose(t, conn, websocket.StatusPolicyViolation)
		})
	}
}

// Message vượt read limit 4KB bị thư viện đóng 1009 (message quá lớn) và không bao giờ tới bước Verify.
func TestGateway_ReadLimit4KB(t *testing.T) {
	r := startRig(t, nil)
	conn := r.dial(t, testOrigin)
	writeText(t, conn, []byte(`{"type":"auth","token":"`+strings.Repeat("a", 5000)+`"}`))
	expectClose(t, conn, websocket.StatusMessageTooBig)
}

func TestGateway_RevokedTokenRejected1008(t *testing.T) {
	r := startRig(t, nil)
	ctx := t.Context()

	tok, jti := r.token(t, authcontract.TokenCitizen, 45, 100, time.Minute)
	if err := r.redis.Set(ctx, authcontract.RevokedTokenKey(jti), "1", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	conn := r.dial(t, testOrigin)
	sendAuth(t, conn, tok)
	expectClose(t, conn, websocket.StatusPolicyViolation)

	// pwv (100) < mốc thu hồi của tài khoản (200) → 1008; token mới hơn mốc (300) vào được.
	id := time.Now().UnixNano()%1_000_000 + 1000
	key := authcontract.RevokedAccountKey(authcontract.TokenStaff, uint(id))
	if err := r.redis.Set(ctx, key, "200", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.redis.Del(t.Context(), key) })
	old, _ := r.token(t, authcontract.TokenStaff, id, 100, time.Minute)
	conn = r.dial(t, testOrigin)
	sendAuth(t, conn, old)
	expectClose(t, conn, websocket.StatusPolicyViolation)
	fresh, _ := r.token(t, authcontract.TokenStaff, id, 300, time.Minute)
	r.login(t, fresh)
}

func TestGateway_RedisDown1011(t *testing.T) {
	// Redis chết: auth đóng 1011 (không phải 1008: token chưa chắc sai); giới hạn upgrade fail-open nên vẫn nâng cấp được.
	r := startRigWithRedis(t, "redis://127.0.0.1:1/0", nil)
	tok, _ := r.token(t, authcontract.TokenCitizen, 45, 0, time.Minute)
	conn := r.dial(t, testOrigin)
	sendAuth(t, conn, tok)
	expectClose(t, conn, websocket.StatusInternalError)
}

func TestGateway_TokenExpiry4001(t *testing.T) {
	r := startRig(t, nil)
	tok, _ := r.token(t, authcontract.TokenCitizen, 45, 0, 2*time.Second)
	conn := r.login(t, tok)
	start := time.Now()
	expectClose(t, conn, realtime.StatusTokenExpired)
	if d := time.Since(start); d > 4*time.Second {
		t.Fatalf("4001 sau %v; muốn ~2s", d)
	}
	eventually(t, "hub về 0", func() bool { return r.hub.Count() == 0 })
}

func TestGateway_MessageAfterAuth1008(t *testing.T) {
	r := startRig(t, nil)
	tok, _ := r.token(t, authcontract.TokenCitizen, 45, 0, time.Minute)
	conn := r.login(t, tok)
	writeText(t, conn, []byte(`{"type":"ping"}`))
	expectClose(t, conn, websocket.StatusPolicyViolation)
	eventually(t, "hub về 0", func() bool { return r.hub.Count() == 0 })
}

// Tối đa 10 socket đã auth / tài khoản: socket thứ 11 bị 1013, các socket cũ giữ nguyên.
func TestGateway_PerAccountCap1013(t *testing.T) {
	r := startRig(t, nil)
	for range 10 {
		tok, _ := r.token(t, authcontract.TokenCitizen, 45, 0, time.Minute)
		r.login(t, tok)
	}
	tok, _ := r.token(t, authcontract.TokenCitizen, 45, 0, time.Minute)
	conn := r.dial(t, testOrigin)
	sendAuth(t, conn, tok)
	expectClose(t, conn, websocket.StatusTryAgainLater)
	if n := r.hub.Count(); n != 10 {
		t.Fatalf("Count = %d; muốn 10", n)
	}
	// Tài khoản khác không bị ảnh hưởng (staff 45 ≠ citizen 45).
	other, _ := r.token(t, authcontract.TokenStaff, 45, 0, time.Minute)
	r.login(t, other)
}
