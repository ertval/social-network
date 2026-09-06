package eventbus

import "encoding/json"

const (
	EventPost         = "post"
	EventPostLiked    = "post.liked"
	EventPostDisliked = "post.disliked"

	EventComment         = "comment"
	EventCommentLiked    = "comment.liked"
	EventCommentDisliked = "comment.disliked"

	EventPostVoteDeleted    = "post.vote.deleted"
	EventCommentVoteDeleted = "comment.vote.deleted"

	EventFollow          = "follow"
	EventFollowRequested = "follow.requested"
	EventFollowAccepted  = "follow.accepted"
	EventFollowDeclined  = "follow.declined"

	EventGroup              = "group"
	EventGroupInvitation    = "group.invitation"
	EventGroupJoinRequested = "group.join.requested"
	EventGroupJoinAccepted  = "group.join.accepted"
	EventGroupJoinDeclined  = "group.join.declined"

	EventGroupInviteAccepted        = "group.invitation.accepted"
	EventGroupInviteAcceptedPending = "group.invitation.accepted_pending"
	EventGroupInviteDeclined        = "group.invitation.declined"

	EventProfileUpdate = "profile.updated"

	EventEvent = "event"
)

const (
	RoutingCreated = "created"
	RoutingDeleted = "deleted"
	RoutingUpdated = "updated"
)

const (
	ResourcePost    = "post"
	ResourceComment = "comment"
	ResourceUser    = "user"
	ResourceGroup   = "group"
	ResourceEvent   = "event"
)

type Notification struct {
	Type               string   `json:"type"`
	RecipientID        string   `json:"recipient_id"`
	ActorID            string   `json:"actor_id"`
	ActorName          string   `json:"actor_name"`
	ActorAvatar        string   `json:"actor_avatar"`
	ResourceType       string   `json:"resource_type"`
	ResourceID         string   `json:"resource_id"`
	JoinRequestID      string   `json:"join_request_id"`
	MultipleRecipients []string `json:"multiple_recipients"`
	ContentText        string   `json:"content_text"`
	ImageURL           string   `json:"image_url"`
	EventID            string   `json:"event_id"`
}

// Publish sends a notification event to the broker, skipping publication when
// there is no real recipient. Self-notifications (RecipientID == ActorID) are
// dropped, and for fan-out notifications the actor is removed from
// MultipleRecipients. If no recipients remain, nothing is published.
func Publish(bus EventBus, exchange, routingKey string, n Notification) error {
	if len(n.MultipleRecipients) > 0 {
		filtered := n.MultipleRecipients[:0]
		for _, r := range n.MultipleRecipients {
			if r != n.ActorID {
				filtered = append(filtered, r)
			}
		}
		n.MultipleRecipients = filtered
		if len(n.MultipleRecipients) == 0 {
			return nil
		}
	} else if n.RecipientID != "" && n.RecipientID == n.ActorID {
		return nil
	}

	body, err := json.Marshal(n)
	if err != nil {
		return err
	}
	return bus.Publish(exchange, routingKey, body)
}
