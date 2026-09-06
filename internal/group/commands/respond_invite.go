package commands

import (
	"context"
	"encoding/json"
	"errors"

	"social-network/internal/group"
	"social-network/internal/pkg/uuid"
	"social-network/internal/platform/eventbus"
	"social-network/internal/user"
)

type RespondInviteCommand struct {
	GroupID   string
	InviteeID string
	Accept    bool
}

// RespondInviteResult reports what happened on an accepted invitation:
// "member" when the invitee joined immediately, "pending" when the invitee's
// acceptance became a join request awaiting the group creator's approval.
type RespondInviteResult string

const (
	RespondInviteMember  RespondInviteResult = "member"
	RespondInvitePending RespondInviteResult = "pending"
)

type RespondInviteHandler struct {
	repo  group.Repository
	bus   eventbus.EventBus
	users user.Repository
}

func NewRespondInviteHandler(repo group.Repository, bus eventbus.EventBus, users user.Repository) *RespondInviteHandler {
	return &RespondInviteHandler{
		repo:  repo,
		bus:   bus,
		users: users,
	}
}

func (h *RespondInviteHandler) Execute(ctx context.Context, cmd RespondInviteCommand) (RespondInviteResult, error) {
	if cmd.GroupID == "" || cmd.InviteeID == "" {
		return "", errors.New("group_id and invitee_id are required")
	}

	inv, err := h.repo.GetInvitation(ctx, cmd.GroupID, cmd.InviteeID)
	if err != nil {
		return "", err
	}

	g, err := h.repo.GetGroupByID(ctx, cmd.GroupID)
	if err != nil {
		return "", err
	}

	if deleteErr := h.repo.DeleteInvitation(ctx, cmd.GroupID, cmd.InviteeID); deleteErr != nil {
		return "", deleteErr
	}

	// Delete the original group_invite notification from the invitee.
	delBody, _ := json.Marshal(eventbus.Notification{
		Type:         eventbus.EventGroupInvitation,
		RecipientID:  cmd.InviteeID,
		ActorID:      inv.InviterID,
		ResourceType: eventbus.ResourceGroup,
		ResourceID:   cmd.GroupID,
	})
	_ = h.bus.Publish("notifications.exchange", eventbus.RoutingDeleted, delBody)

	if !cmd.Accept {
		// Notify the invitee that the invite was declined.
		_ = eventbus.Publish(h.bus, "notifications.exchange", eventbus.RoutingCreated, eventbus.Notification{
			Type:         eventbus.EventGroupInviteDeclined,
			RecipientID:  cmd.InviteeID,
			ActorID:      inv.InviterID,
			ResourceType: eventbus.ResourceGroup,
			ResourceID:   cmd.GroupID,
			ContentText:  g.Title,
		})
		return "", nil
	}

	role, err := h.repo.GetMemberRole(ctx, cmd.GroupID, inv.InviterID)
	if err != nil {
		return "", err
	}

	// Creator invites join the group immediately. Anyone else's invite only
	// becomes a join request that the group creator approves or rejects.
	if role == group.RoleCreator {
		if addErr := h.repo.AddMember(ctx, cmd.GroupID, cmd.InviteeID, group.RoleMember); addErr != nil {
			return "", addErr
		}
		// Notify the invitee that they joined the group.
		_ = eventbus.Publish(h.bus, "notifications.exchange", eventbus.RoutingCreated, eventbus.Notification{
			Type:         eventbus.EventGroupInviteAccepted,
			RecipientID:  cmd.InviteeID,
			ActorID:      inv.InviterID,
			ResourceType: eventbus.ResourceGroup,
			ResourceID:   cmd.GroupID,
			ContentText:  g.Title,
		})
		return RespondInviteMember, nil
	}

	isMember, err := h.repo.IsMember(ctx, cmd.GroupID, cmd.InviteeID)
	if err != nil {
		return "", err
	}
	if isMember {
		return RespondInviteMember, nil
	}

	hasPending, err := h.repo.HasPendingRequest(ctx, cmd.GroupID, cmd.InviteeID)
	if err != nil {
		return "", err
	}

	var jrID string
	createdNew := false
	if !hasPending {
		jr := &group.JoinRequest{
			ID:          uuid.NewProvider().NewUUID(),
			GroupID:     cmd.GroupID,
			RequesterID: cmd.InviteeID,
		}
		if err := h.repo.CreateJoinRequest(ctx, jr); err != nil {
			return "", err
		}
		jrID = jr.ID
		createdNew = true
	} else {
		existing, err := h.repo.GetJoinRequest(ctx, cmd.GroupID, cmd.InviteeID)
		if err != nil {
			return "", err
		}
		jrID = existing.ID
	}

	// Non-creator invite: notify the invitee that acceptance awaits approval.
	_ = eventbus.Publish(h.bus, "notifications.exchange", eventbus.RoutingCreated, eventbus.Notification{
		Type:          eventbus.EventGroupInviteAcceptedPending,
		RecipientID:   cmd.InviteeID,
		ActorID:       inv.InviterID,
		ResourceType:  eventbus.ResourceGroup,
		ResourceID:    cmd.GroupID,
		JoinRequestID: jrID,
		ContentText:   g.Title,
	})

	// Inform the group admins that the invitee wants to join, unless a join
	// request was already pending (they were already notified then).
	if createdNew {
		actor, err := h.users.GetByID(ctx, cmd.InviteeID)
		if err != nil {
			return "", err
		}
		admins, err := h.repo.GetGroupAdmins(ctx, cmd.GroupID)
		if err != nil {
			return "", err
		}
		_ = eventbus.Publish(h.bus, "notifications.exchange", eventbus.RoutingCreated, eventbus.Notification{
			Type:               eventbus.EventGroupJoinRequested,
			ActorID:            actor.ID,
			ActorName:          actor.Nickname,
			ActorAvatar:        actor.AvatarPath,
			ResourceType:       eventbus.ResourceGroup,
			JoinRequestID:      jrID,
			MultipleRecipients: admins,
			ResourceID:         g.ID,
			ContentText:        g.Title,
		})
	}

	return RespondInvitePending, nil
}
