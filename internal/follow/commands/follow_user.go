package commands

import (
	"context"
	"encoding/json"
	"errors"

	"social-network/internal/follow"
	"social-network/internal/platform/eventbus"
	"social-network/internal/user"
)

var ErrSelfFollow = errors.New("cannot follow yourself")

type FollowUserCommand struct {
	FollowerID string
	TargetID   string
}

type FollowUserHandler struct {
	repo    follow.Repository
	privacy follow.UserPrivacyChecker
	bus     eventbus.EventBus
	users   user.Repository
}

func NewFollowUserHandler(repo follow.Repository, privacy follow.UserPrivacyChecker, bus eventbus.EventBus, users user.Repository) *FollowUserHandler {
	return &FollowUserHandler{
		repo:    repo,
		privacy: privacy,
		bus:     bus,
		users:   users,
	}
}

func (h *FollowUserHandler) Execute(ctx context.Context, cmd FollowUserCommand) error {
	if cmd.FollowerID == cmd.TargetID {
		return ErrSelfFollow
	}

	isPrivate, err := h.privacy.IsPrivate(ctx, cmd.TargetID)
	if err != nil {
		return err
	}

	actor, err := h.users.GetByID(ctx, cmd.FollowerID)
	if err != nil {
		return err
	}

	if isPrivate {
		req := &follow.Request{
			FollowerID: cmd.FollowerID,
			FolloweeID: cmd.TargetID,
		}
		err = h.repo.CreateFollowRequest(ctx, req)
		if err != nil {
			return err
		}

		body, _ := json.Marshal(eventbus.Notification{
			Type:         eventbus.EventFollowRequested,
			RecipientID:  cmd.TargetID,
			ActorID:      cmd.FollowerID,
			ActorName:    actor.Nickname,
			ActorAvatar:  actor.AvatarPath,
			ResourceType: eventbus.ResourceUser,
			ResourceID:   cmd.TargetID,
		})
		return h.bus.Publish("notifications.exchange", eventbus.RoutingCreated, body)
	}
	f := &follow.Follow{
		FollowerID: cmd.FollowerID,
		FolloweeID: cmd.TargetID,
	}
	if err = h.repo.CreateFollow(ctx, f); err != nil {
		return err
	}
	body, _ := json.Marshal(eventbus.Notification{
		Type:         eventbus.EventFollow,
		RecipientID:  cmd.TargetID,
		ActorID:      cmd.FollowerID,
		ActorName:    actor.Nickname,
		ActorAvatar:  actor.AvatarPath,
		ResourceType: eventbus.ResourceUser,
		ResourceID:   cmd.TargetID,
	})
	return h.bus.Publish("notifications.exchange", eventbus.RoutingCreated, body)
}
