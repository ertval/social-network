package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"social-network/internal/comment"
	"social-network/internal/pkg/imgutil"
	"social-network/internal/platform/eventbus"
	"social-network/internal/topic"
	"social-network/internal/user"
)

var (
	ErrEmptyUserID  = errors.New("user ID is required")
	ErrEmptyTopicID = errors.New("topic ID is required")
	ErrEmptyContent = errors.New("content is required")
)

type CreateCommentCommand struct {
	UserID    string
	TopicID   int
	Content   string
	ImageData []byte
}

type CreateCommentHandler struct {
	repo   comment.Repository
	bus    eventbus.EventBus
	users  user.Repository
	topics topic.Repository
}

func NewCreateCommentHandler(repo comment.Repository, bus eventbus.EventBus, users user.Repository, topics topic.Repository) *CreateCommentHandler {
	return &CreateCommentHandler{repo: repo, bus: bus, users: users, topics: topics}
}

func (h *CreateCommentHandler) Execute(ctx context.Context, cmd CreateCommentCommand) (*comment.Comment, error) {
	if cmd.UserID == "" {
		return nil, ErrEmptyUserID
	}
	if cmd.TopicID == 0 {
		return nil, ErrEmptyTopicID
	}
	if cmd.Content == "" {
		return nil, ErrEmptyContent
	}

	c := &comment.Comment{
		UserID:  cmd.UserID,
		TopicID: cmd.TopicID,
		Content: cmd.Content,
	}

	if len(cmd.ImageData) > 0 {
		if err := imgutil.ValidateImageHeader(cmd.ImageData); err != nil {
			return nil, fmt.Errorf("image validation: %w", err)
		}
	}

	if err := h.repo.CreateComment(ctx, c); err != nil {
		return nil, err
	}

	actor, _ := h.users.GetByID(ctx, cmd.UserID)
	topic, _ := h.topics.GetTopicByID(ctx, cmd.TopicID, nil)

	body, _ := json.Marshal(eventbus.Notification{
		Type:         eventbus.EventComment,
		RecipientID:  topic.UserID,
		ActorID:      cmd.UserID,
		ActorName:    actor.Nickname,
		ActorAvatar:  actor.AvatarPath,
		ResourceType: eventbus.ResourcePost,
		ResourceID:   strconv.Itoa(cmd.TopicID),
		ContentText:  topic.Content,
		ImageURL:     topic.ImagePath,
	})
	_ = h.bus.Publish("notifications.exchange", eventbus.RoutingCreated, body)

	return c, nil
}
