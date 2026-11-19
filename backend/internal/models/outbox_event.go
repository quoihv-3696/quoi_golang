package models

import "time"

// OutboxEvent là một event chờ relay đẩy sang RabbitMQ (transactional outbox, migration 000014). ID (uuid, DB sinh) là
// event id; Type là routing key; Payload là JSON của payload theo Type / Version (struct trong module events).
type OutboxEvent struct {
	ID          string `gorm:"primaryKey;default:gen_random_uuid()"`
	Aggregate   string
	AggregateID string
	Type        string
	Version     int `gorm:"default:1"`
	Payload     JSON
	RequestID   *string
	// CreatedAt và NextAttemptAt lấy now() của DB (không phải giờ của app) để so với now() trong câu claim / đo độ trễ.
	CreatedAt     time.Time `gorm:"autoCreateTime:false;default:now()"`
	NextAttemptAt time.Time `gorm:"default:now()"`
	PublishedAt   *time.Time
	Attempts      int
	LastError     *string
}
