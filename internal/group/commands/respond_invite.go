package commands

import (
	"context"
	"encoding/json"
	"errors"

	"social-network/internal/group"
	"social-network/internal/platform/eventbus"
)

type RespondInviteCommand struct {
	GroupID   string
	InviteeID string
	Accept    bool
}

type RespondInviteHandler struct {
	repo group.Repository
	bus  eventbus.EventBus
}

func NewRespondInviteHandler(repo group.Repository, bus eventbus.EventBus) *RespondInviteHandler {
	return &RespondInviteHandler{
		repo: repo,
		bus:  bus,
	}
}

func (h *RespondInviteHandler) Execute(ctx context.Context, cmd RespondInviteCommand) error {
	if cmd.GroupID == "" || cmd.InviteeID == "" {
		return errors.New("group_id and invitee_id are required")
	}

	inv, err := h.repo.GetInvitation(ctx, cmd.GroupID, cmd.InviteeID)
	if err != nil {
		return err
	}

	if err := h.repo.DeleteInvitation(ctx, cmd.GroupID, cmd.InviteeID); err != nil {
		return err
	}

	if cmd.Accept {
		if err := h.repo.AddMember(ctx, cmd.GroupID, cmd.InviteeID, group.RoleMember); err != nil {
			return err
		}
	}

	// i didnt add a notification for the accept or decline
	body, _ := json.Marshal(eventbus.Notification{
		Type:         eventbus.EventGroupInvitation,
		RecipientID:  cmd.InviteeID,
		ActorID:      inv.InviterID,
		ResourceType: eventbus.ResourceGroup,
		ResourceID:   cmd.GroupID,
	})
	_ = h.bus.Publish("notifications.exchange", eventbus.RoutingDeleted, body)

	return nil
}
