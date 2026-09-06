package eventbus

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

type recordingBus struct {
	calls []message
}

type message struct {
	exchange   string
	routingKey string
	body       []byte
}

var errSubscribeNotImplemented = errors.New("subscribe not implemented in this test bus")

func (b *recordingBus) Publish(exchange, routingKey string, body []byte) error {
	b.calls = append(b.calls, message{exchange: exchange, routingKey: routingKey, body: body})
	return nil
}

func (b *recordingBus) Subscribe(_ context.Context, _ string) (<-chan Message, error) {
	return nil, errSubscribeNotImplemented
}

func (b *recordingBus) InitTopology(context.Context) error {
	return nil
}

func decode(t *testing.T, body []byte) Notification {
	t.Helper()
	var n Notification
	if err := json.Unmarshal(body, &n); err != nil {
		t.Fatalf("unmarshal published body: %v", err)
	}
	return n
}

func TestPublish_SingleRecipientSelfIsSkipped(t *testing.T) {
	bus := &recordingBus{}
	err := Publish(bus, "notifications.exchange", RoutingCreated, Notification{
		Type:        EventPostLiked,
		RecipientID: "u1",
		ActorID:     "u1",
	})
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if len(bus.calls) != 0 {
		t.Errorf("got %d publish calls, want 0 (self-notification must be skipped)", len(bus.calls))
	}
}

func TestPublish_SingleRecipientNotSelfIsPublished(t *testing.T) {
	bus := &recordingBus{}
	n := Notification{
		Type:         EventComment,
		RecipientID:  "author-1",
		ActorID:      "commenter-1",
		ActorName:    "Commenter",
		ResourceType: ResourcePost,
		ResourceID:   "42",
	}
	err := Publish(bus, "notifications.exchange", RoutingCreated, n)
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if len(bus.calls) != 1 {
		t.Fatalf("got %d publish calls, want 1", len(bus.calls))
	}
	got := decode(t, bus.calls[0].body)
	if got.RecipientID != "author-1" || got.ActorID != "commenter-1" {
		t.Errorf("published notification = %+v, want recipient=author-1 actor=commenter-1", got)
	}
	if bus.calls[0].exchange != "notifications.exchange" || bus.calls[0].routingKey != RoutingCreated {
		t.Errorf("published to %s/%s, want notifications.exchange/created", bus.calls[0].exchange, bus.calls[0].routingKey)
	}
}

func TestPublish_MultipleRecipientsRemovesActor(t *testing.T) {
	bus := &recordingBus{}
	err := Publish(bus, "notifications.exchange", RoutingCreated, Notification{
		Type:               EventEvent,
		ActorID:            "creator-1",
		ResourceType:       ResourceGroup,
		MultipleRecipients: []string{"member-1", "creator-1", "member-2"},
	})
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if len(bus.calls) != 1 {
		t.Fatalf("got %d publish calls, want 1", len(bus.calls))
	}
	got := decode(t, bus.calls[0].body)
	want := []string{"member-1", "member-2"}
	if len(got.MultipleRecipients) != len(want) {
		t.Fatalf("recipients = %v, want %v", got.MultipleRecipients, want)
	}
	for i := range want {
		if got.MultipleRecipients[i] != want[i] {
			t.Errorf("recipients = %v, want %v", got.MultipleRecipients, want)
		}
	}
}

func TestPublish_MultipleRecipientsAllActorIsSkipped(t *testing.T) {
	bus := &recordingBus{}
	err := Publish(bus, "notifications.exchange", RoutingCreated, Notification{
		Type:               EventEvent,
		ActorID:            "creator-1",
		ResourceType:       ResourceGroup,
		MultipleRecipients: []string{"creator-1"},
	})
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if len(bus.calls) != 0 {
		t.Errorf("got %d publish calls, want 0", len(bus.calls))
	}
}

func TestPublish_NoRecipientIsPublished(t *testing.T) {
	bus := &recordingBus{}
	err := Publish(bus, "notifications.exchange", RoutingDeleted, Notification{
		Type:       EventPost,
		ResourceID: "42",
	})
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if len(bus.calls) != 1 {
		t.Fatalf("got %d publish calls, want 1 (cleanup event must be published)", len(bus.calls))
	}
	if bus.calls[0].routingKey != RoutingDeleted {
		t.Errorf("routing key = %q, want %q", bus.calls[0].routingKey, RoutingDeleted)
	}
}
