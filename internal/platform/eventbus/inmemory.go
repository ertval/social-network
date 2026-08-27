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

func (b *InMemoryBroker) Publish(_, routingKey string, body []byte) error {
	b.mu.RLock()
	defer b.mu.RUnlock()

	msg := &InMemoryMessage{
		body:       body,
		routingKey: routingKey,
	}

	for _, chs := range b.subscribers {
		for _, ch := range chs {
			select {
			case ch <- msg:
			default:
				// Channel buffer full; drop to avoid blocking publishers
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
