package commands

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"social-network/internal/event"
	"social-network/internal/platform/eventbus"
	"social-network/internal/user"
)

type spyRSVPEventBus struct {
	published  bool
	exchange   string
	routingKey string
	payload    []byte
	publishErr error
}

func (s *spyRSVPEventBus) Publish(exchange, routingKey string, body []byte) error {
	s.published = true
	s.exchange = exchange
	s.routingKey = routingKey
	s.payload = body
	return s.publishErr
}

func (s *spyRSVPEventBus) InitTopology(_ context.Context) error { return nil }

func (s *spyRSVPEventBus) Subscribe(_ context.Context, _ string) (<-chan eventbus.Message, error) {
	ch := make(chan eventbus.Message)
	close(ch)
	return ch, nil
}

type errUserRepo struct {
	fakeUserRepo

	err error
}

func (e *errUserRepo) GetByID(_ context.Context, _ string) (*user.User, error) {
	return nil, e.err
}

func TestRSVPHandler_ValidationAndExecution(t *testing.T) { //nolint:gocognit
	ctx := context.Background()
	member := &fakeMemberChecker{isMember: true}
	users := &fakeUserRepo{}

	t.Run("empty event ID", func(t *testing.T) {
		repo := newFakeRepo()
		bus := &spyRSVPEventBus{}
		handler := NewRSVPHandler(repo, member, bus, users)
		err := handler.Execute(ctx, RSVPCommand{UserID: "u1", OptionID: "o1"})
		if !errors.Is(err, ErrEventIDRequired) {
			t.Errorf("expected ErrEventIDRequired, got %v", err)
		}
	})

	t.Run("empty user ID", func(t *testing.T) {
		repo := newFakeRepo()
		bus := &spyRSVPEventBus{}
		handler := NewRSVPHandler(repo, member, bus, users)
		err := handler.Execute(ctx, RSVPCommand{EventID: "evt-1", OptionID: "o1"})
		if !errors.Is(err, ErrUserIDRequired) {
			t.Errorf("expected ErrUserIDRequired, got %v", err)
		}
	})

	t.Run("empty option ID", func(t *testing.T) {
		repo := newFakeRepo()
		bus := &spyRSVPEventBus{}
		handler := NewRSVPHandler(repo, member, bus, users)
		err := handler.Execute(ctx, RSVPCommand{EventID: "evt-1", UserID: "u1"})
		if !errors.Is(err, ErrInvalidOption) {
			t.Errorf("expected ErrInvalidOption, got %v", err)
		}
	})

	t.Run("event not found", func(t *testing.T) {
		repo := newFakeRepo()
		bus := &spyRSVPEventBus{}
		handler := NewRSVPHandler(repo, member, bus, users)
		err := handler.Execute(ctx, RSVPCommand{EventID: "nonexistent", UserID: "u1", OptionID: "o1"})
		if !errors.Is(err, event.ErrEventNotFound) {
			t.Errorf("expected ErrEventNotFound, got %v", err)
		}
	})

	t.Run("member checker error", func(t *testing.T) {
		repo := newFakeRepo()
		repo.events["evt-1"] = &event.Event{ID: "evt-1", GroupID: "g1"}
		bus := &spyRSVPEventBus{}
		checkErr := errors.New("db error")
		handler := NewRSVPHandler(repo, &fakeMemberChecker{err: checkErr}, bus, users)
		err := handler.Execute(ctx, RSVPCommand{EventID: "evt-1", UserID: "u1", OptionID: "o1"})
		if !errors.Is(err, checkErr) {
			t.Errorf("expected checkErr, got %v", err)
		}
	})

	t.Run("not group member", func(t *testing.T) {
		repo := newFakeRepo()
		repo.events["evt-1"] = &event.Event{ID: "evt-1", GroupID: "g1"}
		bus := &spyRSVPEventBus{}
		handler := NewRSVPHandler(repo, &fakeMemberChecker{isMember: false}, bus, users)
		err := handler.Execute(ctx, RSVPCommand{EventID: "evt-1", UserID: "u1", OptionID: "o1"})
		if !errors.Is(err, ErrNotGroupMember) {
			t.Errorf("expected ErrNotGroupMember, got %v", err)
		}
	})

	t.Run("option not found", func(t *testing.T) {
		repo := newFakeRepo()
		repo.events["evt-1"] = &event.Event{ID: "evt-1", GroupID: "g1"}
		bus := &spyRSVPEventBus{}
		handler := NewRSVPHandler(repo, member, bus, users)
		err := handler.Execute(ctx, RSVPCommand{EventID: "evt-1", UserID: "u1", OptionID: "nonexistent"})
		if !errors.Is(err, event.ErrOptionNotFound) {
			t.Errorf("expected ErrOptionNotFound, got %v", err)
		}
	})

	t.Run("option belongs to different event", func(t *testing.T) {
		repo := newFakeRepo()
		repo.events["evt-1"] = &event.Event{ID: "evt-1", GroupID: "g1"}
		repo.events["evt-2"] = &event.Event{ID: "evt-2", GroupID: "g1"}
		repo.options["evt-2"] = []event.Option{{ID: "opt-2", EventID: "evt-2", Label: "going"}}
		bus := &spyRSVPEventBus{}
		handler := NewRSVPHandler(repo, member, bus, users)
		err := handler.Execute(ctx, RSVPCommand{EventID: "evt-1", UserID: "u1", OptionID: "opt-2"})
		if !errors.Is(err, ErrInvalidOption) {
			t.Errorf("expected ErrInvalidOption, got %v", err)
		}
	})

	t.Run("user repo error", func(t *testing.T) {
		repo := newFakeRepo()
		repo.events["evt-1"] = &event.Event{ID: "evt-1", GroupID: "g1", CreatorID: "creator-1"}
		repo.options["evt-1"] = []event.Option{{ID: "opt-1", EventID: "evt-1", Label: "Going"}}
		bus := &spyRSVPEventBus{}
		userErr := errors.New("user lookup failed")
		handler := NewRSVPHandler(repo, member, bus, &errUserRepo{err: userErr})
		err := handler.Execute(ctx, RSVPCommand{EventID: "evt-1", UserID: "u1", OptionID: "opt-1"})
		if !errors.Is(err, userErr) {
			t.Errorf("expected userErr, got %v", err)
		}
		if bus.published {
			t.Error("event should not have been published on user error")
		}
	})

	t.Run("success with notification publish", func(t *testing.T) {
		repo := newFakeRepo()
		repo.events["evt-1"] = &event.Event{
			ID:        "evt-1",
			GroupID:   "g1",
			CreatorID: "creator-1",
			Title:     "Board Games Night",
		}
		repo.options["evt-1"] = []event.Option{{ID: "opt-1", EventID: "evt-1", Label: "Going"}}
		bus := &spyRSVPEventBus{}
		handler := NewRSVPHandler(repo, member, bus, users)

		err := handler.Execute(ctx, RSVPCommand{EventID: "evt-1", UserID: "u1", OptionID: "opt-1"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if !bus.published {
			t.Fatal("expected notification to be published")
		}
		if bus.exchange != "notifications.exchange" {
			t.Errorf("exchange = %q, want notifications.exchange", bus.exchange)
		}
		if bus.routingKey != eventbus.RoutingCreated {
			t.Errorf("routingKey = %q, want %q", bus.routingKey, eventbus.RoutingCreated)
		}

		var notif eventbus.Notification
		if err := json.Unmarshal(bus.payload, &notif); err != nil {
			t.Fatalf("failed to unmarshal notification payload: %v", err)
		}

		if notif.Type != eventbus.EventRSVPCreated {
			t.Errorf("notif.Type = %q, want %q", notif.Type, eventbus.EventRSVPCreated)
		}
		if notif.RecipientID != "creator-1" {
			t.Errorf("notif.RecipientID = %q, want creator-1", notif.RecipientID)
		}
		if notif.ActorID != "u1" {
			t.Errorf("notif.ActorID = %q, want u1", notif.ActorID)
		}
		if notif.ActorName != "u1-name" {
			t.Errorf("notif.ActorName = %q, want u1-name", notif.ActorName)
		}
		if notif.ResourceType != eventbus.ResourceEvent {
			t.Errorf("notif.ResourceType = %q, want %q", notif.ResourceType, eventbus.ResourceEvent)
		}
		if notif.ResourceID != "g1" {
			t.Errorf("notif.ResourceID = %q, want g1", notif.ResourceID)
		}
		if notif.EventID != "evt-1" {
			t.Errorf("notif.EventID = %q, want evt-1", notif.EventID)
		}
		if notif.ContentText != "Going" {
			t.Errorf("notif.ContentText = %q, want Going", notif.ContentText)
		}
	})
}
