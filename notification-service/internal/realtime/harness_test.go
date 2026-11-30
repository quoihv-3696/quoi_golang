package realtime_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"

	"github.com/awesome-academy/quoi_golang/events/authcontract"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/realtime"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/server"
)

const (
	testOrigin   = "http://localhost:3000"
	defaultRedis = "redis://localhost:6381/14"
	waitTimeout  = 5 * time.Second
)

func testRedisURL() string {
	if u := os.Getenv("TEST_REDIS_URL"); u != "" {
		return u
	}
	return defaultRedis
}

func randHex(t *testing.T) string {
	t.Helper()
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

// rig là một gateway thật (Echo + httptest) với Redis DB test và cặp khóa riêng của test.
type rig struct {
	srv   *httptest.Server
	hub   *realtime.Hub
	redis *redis.Client
	priv  ed25519.PrivateKey
}

// startRig dựng gateway; tune chỉnh Options trước khi tạo. Mặc định: giới hạn upgrade rộng + bucket riêng mỗi test (test
// song song / chạy lại không dùng chung bucket 127.0.0.1).
func startRig(t *testing.T, tune func(*realtime.Options)) *rig {
	t.Helper()
	return startRigWithRedis(t, testRedisURL(), tune)
}

func startRigWithRedis(t *testing.T, redisURL string, tune func(*realtime.Options)) *rig {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	rdb, err := realtime.NewRedisClient(redisURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdb.Close() })
	hub := realtime.NewHub()
	o := realtime.Options{
		Hub: hub, Verifier: authcontract.NewVerifier(pub, authcontract.NewRedisRevocationStore(rdb)),
		AllowedOrigins: []string{testOrigin}, Redis: rdb, RateKeyPrefix: randHex(t) + ":",
		UpgradeLimit: redisLimit(10000), PongTimeout: time.Second,
	}
	if tune != nil {
		tune(&o)
	}
	gw := realtime.NewGateway(o)
	srv := httptest.NewServer(server.New(server.Deps{WS: gw.Handle, Realtime: hub}))
	t.Cleanup(func() {
		hub.CloseAll(websocket.StatusGoingAway, time.Second)
		srv.Close()
	})
	return &rig{srv: srv, hub: hub, redis: rdb, priv: priv}
}

func (r *rig) wsURL() string { return "ws" + strings.TrimPrefix(r.srv.URL, "http") + "/ws" }

// token ký access token của tài khoản typ:id, sống ttl.
func (r *rig) token(t *testing.T, typ authcontract.TokenType, id int64, pwv int64, ttl time.Duration) (tok, jti string) {
	t.Helper()
	jti = randHex(t)
	tok, err := authcontract.Sign(r.priv, &authcontract.Claims{
		RegisteredClaims: jwt.RegisteredClaims{ID: jti, Subject: strconv.FormatInt(id, 10),
			IssuedAt: jwt.NewNumericDate(time.Now()), ExpiresAt: jwt.NewNumericDate(time.Now().Add(ttl))},
		Type: typ, PasswordVersion: pwv,
	})
	if err != nil {
		t.Fatal(err)
	}
	return tok, jti
}

// dial mở WebSocket với Origin cho trước (chưa auth).
func (r *rig) dial(t *testing.T, origin string) *websocket.Conn {
	t.Helper()
	conn, _, err := r.tryDial(origin)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.CloseNow() })
	return conn
}

func (r *rig) tryDial(origin string) (*websocket.Conn, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()
	opts := &websocket.DialOptions{}
	if origin != "" {
		opts.HTTPHeader = map[string][]string{"Origin": {origin}}
	}
	conn, resp, err := websocket.Dial(ctx, r.wsURL(), opts)
	status := 0
	if resp != nil {
		status = resp.StatusCode
	}
	return conn, status, err
}

// login mở socket, gửi auth và chờ auth_ok.
func (r *rig) login(t *testing.T, token string) *websocket.Conn {
	t.Helper()
	conn := r.dial(t, testOrigin)
	sendAuth(t, conn, token)
	if msg := readJSON(t, conn); msg["type"] != "auth_ok" {
		t.Fatalf("muốn auth_ok, nhận %v", msg)
	}
	return conn
}

func sendAuth(t *testing.T, conn *websocket.Conn, token string) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"type": "auth", "token": token})
	writeText(t, conn, body)
}

func writeText(t *testing.T, conn *websocket.Conn, body []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()
	if err := conn.Write(ctx, websocket.MessageText, body); err != nil {
		t.Fatalf("ghi: %v", err)
	}
}

func readJSON(t *testing.T, conn *websocket.Conn) map[string]any {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("đọc: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("message %q không phải JSON: %v", data, err)
	}
	return m
}

// expectClose đọc tới khi socket đóng và so mã đóng.
func expectClose(t *testing.T, conn *websocket.Conn, want websocket.StatusCode) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()
	for {
		if _, _, err := conn.Read(ctx); err != nil {
			if got := websocket.CloseStatus(err); got != want {
				t.Fatalf("mã đóng = %d (%v); muốn %d", got, err, want)
			}
			return
		}
	}
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("quá hạn chờ: %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// closedWithin: socket bị đóng trong d (đọc có hạn: hết hạn thì thư viện đóng conn, chỉ dùng ở cuối test).
func closedWithin(conn *websocket.Conn, d time.Duration) bool {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	_, _, err := conn.Read(ctx)
	return websocket.CloseStatus(err) != -1
}
