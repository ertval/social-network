package commands

import (
	"context"
	"encoding/json"

	"social-network/internal/event"
	"social-network/internal/platform/eventbus"
	"social-network/internal/user"
)

// GroupMembershipChecker reports whether a user belongs to a group.
type GroupMembershipChecker interface {
	IsMember(ctx context.Context, groupID, userID string) (bool, error)
}

type RSVPCommand struct {
	EventID  string
	UserID   string
	OptionID string
}

type RSVPHandler struct {
	repo   event.Repository
	member GroupMembershipChecker
	bus    eventbus.EventBus
	users  user.Repository
}

func NewRSVPHandler(repo event.Repository, member GroupMembershipChecker, bus eventbus.EventBus, users user.Repository) *RSVPHandler {
	return &RSVPHandler{
		repo:   repo,
		member: member,
		bus:    bus,
		users:  users,
	}
}

func (h *RSVPHandler) Execute(ctx context.Context, cmd RSVPCommand) error {
	if cmd.EventID == "" {
		return ErrEventIDRequired
	}
	if cmd.UserID == "" {
		return ErrUserIDRequired
	}
	if cmd.OptionID == "" {
		return ErrInvalidOption
	}

	e, err := h.repo.GetEvent(ctx, cmd.EventID)
	if err != nil {
		return err
	}

	isMember, err := h.member.IsMember(ctx, e.GroupID, cmd.UserID)
	if err != nil {
		return err
	}
	if !isMember {
		return ErrNotGroupMember
	}

	opt, err := h.repo.GetOption(ctx, cmd.OptionID)
	if err != nil {
		return err
	}
	if opt.EventID != cmd.EventID {
		return ErrInvalidOption
	}

	rsvp := &event.RSVP{
		EventID:  cmd.EventID,
		UserID:   cmd.UserID,
		OptionID: cmd.OptionID,
	}

	if err := h.repo.UpsertRSVP(ctx, rsvp); err != nil {
		return err
	}

	actor, err := h.users.GetByID(ctx, cmd.UserID)
	if err != nil {
		return err
	}

	payload, _ := json.Marshal(eventbus.Notification{
		Type:         eventbus.EventRSVPCreated,
		RecipientID:  e.CreatorID,
		ActorID:      cmd.UserID,
		ActorName:    actor.Nickname,
		ActorAvatar:  actor.AvatarPath,
		ResourceType: eventbus.ResourceEvent,
		ResourceID:   e.GroupID,
		ContentText:  opt.Label,
		EventID:      e.ID,
	})
	_ = h.bus.Publish("notifications.exchange", eventbus.RoutingCreated, payload)

	return nil
}
