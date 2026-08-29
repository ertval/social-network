package bootstrap

import (
	"fmt"
	"testing"
	"time"

	"social-network/internal/platform/eventbus"
)

// TestAuditCompliance_Notifications tests all audit checklist criteria for:
// - Follow request notification event publication.
// - Group invitation notification event publication.
// - Group join request notification event publication.
// - Group event created notification broadcast to group members.
func TestAuditCompliance_Notifications(t *testing.T) {
	t.Parallel()

	env := setupAuditEnv(t)
	ts := time.Now().UnixNano()

	aliceEmail := fmt.Sprintf("alice_notif_%d@audit.test", ts)
	bobEmail := fmt.Sprintf("bob_notif_%d@audit.test", ts)
	charlieEmail := fmt.Sprintf("charlie_notif_%d@audit.test", ts)

	aliceID, _, _ := env.registerUser(t, aliceEmail, "Password123!", "Alice", "Notif", fmt.Sprintf("antf_%d", ts%10000), "1991-01-01", "female", "Alice notif", testAuditPNG, "a.png")
	bobID, _, _ := env.registerUser(t, bobEmail, "Password123!", "Bob", "Notif", fmt.Sprintf("bntf_%d", (ts+1)%10000), "1992-02-02", "male", "Bob notif", testAuditJPEG, "b.jpg")
	charlieID, _, _ := env.registerUser(t, charlieEmail, "Password123!", "Charlie", "Notif", fmt.Sprintf("cntf_%d", (ts+2)%10000), "1993-03-03", "male", "Charlie notif", testAuditGIF, "c.gif")

	aliceToken, _, _ := env.login(t, aliceEmail, "Password123!")
	bobToken, _, _ := env.login(t, bobEmail, "Password123!")
	charlieToken, _, _ := env.login(t, charlieEmail, "Password123!")

	var groupID string

	t.Run("1_FollowRequestNotification", func(t *testing.T) {
		// Alice sets profile to private
		env.togglePrivacy(t, aliceToken, true)

		// Bob sends follow request
		env.followUser(t, bobToken, aliceID)

		// Verify event bus published EventFollowRequested for Alice
		ev := env.bus.FindEvent(eventbus.EventFollowRequested)
		if ev == nil {
			t.Fatalf("EventFollowRequested not found in recorded events: %+v", env.bus.Events())
		}
		if ev.Notif.RecipientID != aliceID {
			t.Fatalf("expected recipient %s, got %s", aliceID, ev.Notif.RecipientID)
		}
		if ev.Notif.ActorID != bobID {
			t.Fatalf("expected actor %s, got %s", bobID, ev.Notif.ActorID)
		}
	})

	t.Run("2_GroupInvitationNotification", func(t *testing.T) {
		// Alice switches to public, Bob follows Alice so Alice can invite connected user Bob
		env.togglePrivacy(t, aliceToken, false)
		env.followUser(t, bobToken, aliceID)

		var err error
		groupID, _, err = env.createGroup(t, aliceToken, "Event Bus Notification Guild", "Audit testing group")
		if err != nil {
			t.Fatalf("create group: %v", err)
		}

		// Alice invites Bob
		env.inviteGroupMember(t, aliceToken, groupID, bobID)

		// Verify event bus published EventGroupInvitation for Bob
		ev := env.bus.FindEvent(eventbus.EventGroupInvitation)
		if ev == nil {
			t.Fatalf("EventGroupInvitation not found in recorded events: %+v", env.bus.Events())
		}
		if ev.Notif.RecipientID != bobID {
			t.Fatalf("expected recipient %s, got %s", bobID, ev.Notif.RecipientID)
		}
		if ev.Notif.ActorID != aliceID {
			t.Fatalf("expected actor %s, got %s", aliceID, ev.Notif.ActorID)
		}

		// Bob accepts invite
		env.respondGroupInvite(t, bobToken, groupID, "accept")
	})

	t.Run("3_GroupJoinRequestNotification", func(t *testing.T) {
		// Charlie requests to join Alice's group
		reqID, _, err := env.requestGroupJoin(t, charlieToken, groupID)
		if err != nil || reqID == "" {
			t.Fatalf("request group join: %v", err)
		}

		// Verify event bus published EventGroupJoinRequested with recipient or multiple recipients containing Alice (admin)
		ev := env.bus.FindEvent(eventbus.EventGroupJoinRequested)
		if ev == nil {
			t.Fatalf("EventGroupJoinRequested not found in recorded events: %+v", env.bus.Events())
		}
		hasAdminRecipient := ev.Notif.RecipientID == aliceID
		if !hasAdminRecipient {
			for _, rec := range ev.Notif.MultipleRecipients {
				if rec == aliceID {
					hasAdminRecipient = true
					break
				}
			}
		}
		if !hasAdminRecipient {
			t.Fatalf("group admin %s not among recipients of join request notification: %+v", aliceID, ev.Notif)
		}

		// Alice approves Charlie
		env.respondGroupJoin(t, aliceToken, reqID, "accept")
	})

	t.Run("4_GroupEventCreatedNotification", func(t *testing.T) {
		eventTime := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
		options := []string{"Attending", "Decline"}

		// Alice creates event in group where Bob and Charlie are members
		_, _, _, err := env.createGroupEvent(t, aliceToken, groupID, "Notification Pipeline Architecture Review", "Deep dive into messaging", eventTime, options)
		if err != nil {
			t.Fatalf("create group event: %v", err)
		}

		// Verify event bus published EventEvent
		ev := env.bus.FindEvent(eventbus.EventEvent)
		if ev == nil {
			t.Fatalf("EventEvent not found in recorded events: %+v", env.bus.Events())
		}

		hasBob, hasCharlie := false, false
		for _, rec := range ev.Notif.MultipleRecipients {
			if rec == bobID {
				hasBob = true
			}
			if rec == charlieID {
				hasCharlie = true
			}
		}
		if !hasBob || !hasCharlie {
			t.Fatalf("missing group members in event notification broadcast (bob=%v, charlie=%v): %+v", hasBob, hasCharlie, ev.Notif.MultipleRecipients)
		}
	})
}
