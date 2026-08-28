package eventbus

import (
	"context"
	"sync"
)

// InMemoryMessage implements Message for the in-process event broker.
type InMemoryMessage struct {
	body       []byte
	routingKey string
}

func (m *InMemoryMessage) Body() []byte       { return m.body }
func (m *InMemoryMessage) RoutingKey() string { return m.routingKey }
func (m *InMemoryMessage) Ack() error         { return nil }
func (m *InMemoryMessage) Nack(bool) error    { return nil }

// InMemoryBroker provides an in-process, channel-based event bus that does
// not require any external broker connection.
type InMemoryBroker struct {
	mu          sync.RWMutex
	subscribers map[string][]chan Message
}

func NewInMemoryBroker() EventBus {
	return &InMemoryBroker{
		subscribers: make(map[string][]chan Message),
	}
}

func (b *InMemoryBroker) InitTopology(_ context.Context) error {
	return nil
}

func (b *InMemoryBroker) Publish(exchange, routingKey string, body []byte) error {
	b.mu.RLock()
	defer b.mu.RUnlock()

	msg := &InMemoryMessage{
		body:       body,
		routingKey: routingKey,
	}

	// Broadcast to all queues — intentional for hermetic tests where routing
	// topology (gobroker_schema.json) is not enforced. exchange/routingKey are
	// preserved on the message for consumer filtering.
	_ = exchange
	for _, chs := range b.subscribers {
		for _, ch := range chs {
			select {
			case ch <- msg:
			default:
				// Channel buffer 100 full; drop to avoid blocking publishers.
				// In tests this indicates consumer lag — increase buffer or add consumer.
			}
		}
	}
	return nil
}

func (b *InMemoryBroker) Subscribe(ctx context.Context, queue string) (<-chan Message, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	ch := make(chan Message, 100)
	b.subscribers[queue] = append(b.subscribers[queue], ch)

	go func() {
		<-ctx.Done()
		b.mu.Lock()
		defer b.mu.Unlock()
		chs := b.subscribers[queue]
		for i, c := range chs {
			if c == ch {
				b.subscribers[queue] = append(chs[:i], chs[i+1:]...)
				close(ch)
				break
			}
		}
	}()

	return ch, nil
}
