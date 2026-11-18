// Package events là hợp đồng message giữa các service PSMS qua RabbitMQ: envelope chung, exchange và routing key.
// Package gốc không phụ thuộc thư viện ngoài để mọi module import được; payload từng loại event thêm dần theo phase.
package events

import (
	"encoding/json"
	"time"
)

// Envelope bọc mọi event gửi qua Exchange. ID là id duy nhất của event (consumer chống xử lý trùng theo ID vì giao
// at-least-once), Type đồng thời là routing key, Version là phiên bản schema của Payload.
type Envelope struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	Version    int             `json:"version"`
	OccurredAt time.Time       `json:"occurred_at"`
	RequestID  string          `json:"request_id,omitempty"`
	Payload    json.RawMessage `json:"payload"`
}
