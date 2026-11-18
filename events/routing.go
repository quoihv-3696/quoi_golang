package events

// Exchange là topic exchange bền nhận mọi event; routing key = Envelope.Type.
const (
	Exchange     = "psms.events"
	ExchangeKind = "topic"
)

// QueueBinding là một queue và các routing key (pattern topic) nó nhận từ Exchange.
type QueueBinding struct {
	Queue string
	Keys  []string
}
