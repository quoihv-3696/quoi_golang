package main

import (
	"time"

	"github.com/coder/websocket"
	"github.com/redis/go-redis/v9"

	"github.com/awesome-academy/quoi_golang/events/authcontract"
	"github.com/awesome-academy/quoi_golang/events/rabbitmq"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/config"
	"github.com/awesome-academy/quoi_golang/notification-service/internal/realtime"
)

// hubCloseWait là thời gian chờ các socket gửi xong khung đóng 1001 khi tắt.
const hubCloseWait = 3 * time.Second

// realtimePipeline gom gateway WebSocket: Hub socket, handler /ws và consumer push gắn vào broker.
type realtimePipeline struct {
	hub     *realtime.Hub
	gateway *realtime.Gateway
	redis   *redis.Client
}

// newRealtimePipeline dựng Redis (đọc key thu hồi của API, đếm upgrade), Hub, Gateway và PushConsumer, gắn consumer vào
// broker (chưa chạy tới khi broker.Run nối được). Redis chưa nối được lúc này không chặn khởi động: auth lúc đó đóng 1011
// tới khi Redis lên lại.
func newRealtimePipeline(cfg config.Config, broker *rabbitmq.Conn) (*realtimePipeline, error) {
	rdb, err := realtime.NewRedisClient(cfg.RedisURL)
	if err != nil {
		return nil, err
	}
	hub := realtime.NewHub()
	gateway := realtime.NewGateway(realtime.Options{
		Hub:            hub,
		Verifier:       authcontract.NewVerifier(cfg.JWTPublicKey, authcontract.NewRedisRevocationStore(rdb)),
		AllowedOrigins: cfg.WSAllowedOrigins,
		Redis:          rdb,
	})
	realtime.NewPushConsumer(hub, "").Attach(broker)
	return &realtimePipeline{hub: hub, gateway: gateway, redis: rdb}, nil
}

// stop đóng mọi socket với 1001 (socket đã hijack không được http.Server.Shutdown đóng) rồi đóng Redis.
func (p *realtimePipeline) stop() {
	p.hub.CloseAll(websocket.StatusGoingAway, hubCloseWait)
	_ = p.redis.Close()
}
