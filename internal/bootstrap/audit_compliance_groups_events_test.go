package bootstrap

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

// TestAuditCompliance_GroupsAndEvents tests all audit checklist criteria for:
// - Creating groups with title and description.
// - Group invitations (invite user -> accept invitation -> become member).
// - Group join requests (request to join -> admin accepts -> become member).
// - Group posts and comments with multi-format image attachments (PNG, JPG).
// - Group events with custom options ("Going", "Maybe", "Not Going") and RSVP responses.
func TestAuditCompliance_GroupsAndEvents(t *testing.T) {
	t.Parallel()

	env := setupAuditEnv(t)
	ts := time.Now().UnixNano()

	aliceEmail := fmt.Sprintf("alice_grp_%d@audit.test", ts)
	bobEmail := fmt.Sprintf("bob_grp_%d@audit.test", ts)
	charlieEmail := fmt.Sprintf("charlie_grp_%d@audit.test", ts)

	aliceID, _, _ := env.registerUser(t, aliceEmail, "Password123!", "Alice", "GroupAdmin", fmt.Sprintf("agrp_%d", ts%10000), "1991-01-01", "female", "Group admin", testAuditPNG, "a.png")
	bobID, _, _ := env.registerUser(t, bobEmail, "Password123!", "Bob", "GroupInvitee", fmt.Sprintf("bgrp_%d", (ts+1)%10000), "1992-02-02", "male", "Group invitee", testAuditJPEG, "b.jpg")
	charlieID, _, _ := env.registerUser(t, charlieEmail, "Password123!", "Charlie", "GroupRequester", fmt.Sprintf("cgrp_%d", (ts+2)%10000), "1993-03-03", "male", "Group requester", testAuditGIF, "c.gif")

	aliceToken, _, _ := env.login(t, aliceEmail, "Password123!")
	bobToken, _, _ := env.login(t, bobEmail, "Password123!")
	charlieToken, _, _ := env.login(t, charlieEmail, "Password123!")

	var (
		groupID   string
		postID    string
		eventID   string
		optionIDs []map[string]any
	)

	t.Run("1_CreateGroupAndMemberships", func(t *testing.T) {
		var err error
		var code int

		// Bob follows Alice so Alice can invite connected user Bob
		env.followUser(t, bobToken, aliceID)

		// 1. Alice creates group
		groupID, code, err = env.createGroup(t, aliceToken, "Distributed Systems Working Group", "Collaborative study on consensus algorithms")
		if err != nil || code != http.StatusCreated || groupID == "" {
			t.Fatalf("create group: code=%d err=%v id=%s", code, err, groupID)
		}

		// 2. Alice invites Bob to the group
		_, code, err = env.inviteGroupMember(t, aliceToken, groupID, bobID)
		if err != nil || code != http.StatusCreated {
			t.Fatalf("invite Bob: code=%d err=%v", code, err)
		}

		// Bob accepts the invitation
		code, err = env.respondGroupInvite(t, bobToken, groupID, "accept")
		if err != nil || code != http.StatusOK {
			t.Fatalf("Bob accept invite: code=%d err=%v", code, err)
		}

		// 3. Charlie requests to join the group
		requestID, code, err := env.requestGroupJoin(t, charlieToken, groupID)
		if err != nil || code != http.StatusCreated || requestID == "" {
			t.Fatalf("Charlie request join: code=%d err=%v id=%s", code, err, requestID)
		}

		// Alice views pending join requests
		pendingRequests, _, err := env.getPendingGroupJoinRequests(t, aliceToken, groupID)
		if err != nil {
			t.Fatalf("get pending requests: %v", err)
		}
		if len(pendingRequests) == 0 {
			t.Fatalf("expected at least 1 pending join request, got: %+v", pendingRequests)
		}

		// Alice approves Charlie's join request
		code, err = env.respondGroupJoin(t, aliceToken, requestID, "accept")
		if err != nil || code != http.StatusOK {
			t.Fatalf("Alice approve Charlie join: code=%d err=%v", code, err)
		}

		// Verify members list contains Alice (admin), Bob (member), and Charlie (member)
		members, _, err := env.getGroupMembers(t, aliceToken, groupID)
		if err != nil {
			t.Fatalf("get group members: %v", err)
		}
		if len(members) < 3 {
			t.Fatalf("expected 3 group members, got %d: %+v", len(members), members)
		}
		hasAlice, hasBob, hasCharlie := false, false, false
		for _, m := range members {
			id := fmt.Sprintf("%v", m["userId"])
			if id == "" {
				id = fmt.Sprintf("%v", m["id"])
			}
			if id == aliceID {
				hasAlice = true
			}
			if id == bobID {
				hasBob = true
			}
			if id == charlieID {
				hasCharlie = true
			}
		}
		if !hasAlice || !hasBob || !hasCharlie {
			t.Fatalf("missing expected group members (alice=%v, bob=%v, charlie=%v): %+v", hasAlice, hasBob, hasCharlie, members)
		}
	})

	t.Run("2_GroupPostsAndCommentsWithImages", func(t *testing.T) {
		var err error
		var code int

		// Alice creates group post with PNG attachment
		postID, code, err = env.createGroupPost(t, aliceToken, groupID, "Raft Consensus Walkthrough", "Detailed diagrams and leader election steps", testAuditPNG, "raft.png")
		if err != nil || code != http.StatusCreated || postID == "" {
			t.Fatalf("create group post: code=%d err=%v id=%s", code, err, postID)
		}

		// Bob creates a comment on the group post with JPEG attachment
		commentID, code, err := env.createGroupPostComment(t, bobToken, postID, "Great diagrams, very intuitive.", testAuditJPEG, "bob_feedback.jpg")
		if err != nil || code != http.StatusCreated || commentID == "" {
			t.Fatalf("create group post comment: code=%d err=%v id=%s", code, err, commentID)
		}

		// Charlie fetches group feed and verifies post presence
		feed, _, err := env.getGroupFeed(t, charlieToken, groupID)
		if err != nil {
			t.Fatalf("get group feed: %v", err)
		}
		foundPost := false
		for _, p := range feed {
			if fmt.Sprintf("%v", p["id"]) == postID {
				foundPost = true
				if p["title"] != "Raft Consensus Walkthrough" {
					t.Fatalf("unexpected group post title: %+v", p["title"])
				}
				break
			}
		}
		if !foundPost {
			t.Fatalf("group post %s not found in group feed: %+v", postID, feed)
		}
	})

	t.Run("3_GroupEventsAndRSVPs", func(t *testing.T) {
		var err error
		var code int

		// Scheduled event 7 days from now in RFC3339 format
		eventTime := time.Now().Add(7 * 24 * time.Hour).UTC().Format(time.RFC3339)
		options := []string{"Going", "Maybe", "Not Going"}

		// Alice creates group event
		eventID, optionIDs, code, err = env.createGroupEvent(t, aliceToken, groupID, "Consensus Protocols Workshop", "Hands-on session building Raft in Go", eventTime, options)
		if err != nil || code != http.StatusCreated || eventID == "" {
			t.Fatalf("create group event: code=%d err=%v id=%s", code, err, eventID)
		}
		if len(optionIDs) < 3 {
			t.Fatalf("expected 3 RSVP options, got: %+v", optionIDs)
		}

		var goingOptID, maybeOptID string
		for _, opt := range optionIDs {
			label := fmt.Sprintf("%v", opt["label"])
			id := fmt.Sprintf("%v", opt["id"])
			if label == "Going" {
				goingOptID = id
			}
			if label == "Maybe" {
				maybeOptID = id
			}
		}
		if goingOptID == "" || maybeOptID == "" {
			t.Fatalf("failed to resolve option IDs: %+v", optionIDs)
		}

		// Bob responds "Going"
		code, err = env.respondToEvent(t, bobToken, eventID, goingOptID)
		if err != nil || code != http.StatusOK {
			t.Fatalf("Bob RSVP going: code=%d err=%v", code, err)
		}

		// Charlie responds "Maybe"
		code, err = env.respondToEvent(t, charlieToken, eventID, maybeOptID)
		if err != nil || code != http.StatusOK {
			t.Fatalf("Charlie RSVP maybe: code=%d err=%v", code, err)
		}

		// Query event RSVPs
		rsvps, _, err := env.listEventRSVPs(t, aliceToken, eventID)
		if err != nil {
			t.Fatalf("list event RSVPs: %v", err)
		}
		if len(rsvps) < 2 {
			t.Fatalf("expected at least 2 RSVP option summaries, got: %+v", rsvps)
		}

		foundBobGoing := false
		foundCharlieMaybe := false
		for _, r := range rsvps {
			optID := fmt.Sprintf("%v", r["optionId"])
			if optID == "" {
				optID = fmt.Sprintf("%v", r["id"])
			}
			optLabel := fmt.Sprintf("%v", r["optionLabel"])
			if optLabel == "" {
				optLabel = fmt.Sprintf("%v", r["label"])
			}

			if optID == goingOptID || optLabel == "Going" {
				if users, ok := r["users"].([]any); ok {
					for _, u := range users {
						if uMap, ok := u.(map[string]any); ok && uMap["id"] == bobID {
							foundBobGoing = true
						}
					}
				}
			}
			if optID == maybeOptID || optLabel == "Maybe" {
				if users, ok := r["users"].([]any); ok {
					for _, u := range users {
						if uMap, ok := u.(map[string]any); ok && uMap["id"] == charlieID {
							foundCharlieMaybe = true
						}
					}
				}
			}
		}
		if !foundBobGoing || !foundCharlieMaybe {
			t.Fatalf("expected RSVPs not found in list (bobGoing=%v, charlieMaybe=%v): %+v", foundBobGoing, foundCharlieMaybe, rsvps)
		}
	})
}
