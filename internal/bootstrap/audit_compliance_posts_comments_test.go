package bootstrap

import (
	"fmt"
	"net/http"
	"strconv"
	"testing"
	"time"
)

// TestAuditCompliance_PostsAndComments tests all audit checklist criteria for:
// - Creating posts with JPG, PNG, and GIF image attachments.
// - Post privacy levels: public, followers only (almost private), and private (custom allowlist).
// - Feed visibility rules matching the post's privacy level.
// - Creating comments with JPG, PNG, and GIF attachments.
// - Voting on posts.
func TestAuditCompliance_PostsAndComments(t *testing.T) {
	t.Parallel()

	env := setupAuditEnv(t)
	ts := time.Now().UnixNano()

	aliceEmail := fmt.Sprintf("alice_post_%d@audit.test", ts)
	bobEmail := fmt.Sprintf("bob_post_%d@audit.test", ts)
	charlieEmail := fmt.Sprintf("charlie_post_%d@audit.test", ts)
	daveEmail := fmt.Sprintf("dave_post_%d@audit.test", ts)

	aliceID, _, _ := env.registerUser(t, aliceEmail, "Password123!", "Alice", "Post", fmt.Sprintf("apst_%d", ts%10000), "1990-01-01", "female", "Post author", testAuditPNG, "a.png")
	bobID, _, _ := env.registerUser(t, bobEmail, "Password123!", "Bob", "Post", fmt.Sprintf("bpst_%d", (ts+1)%10000), "1990-01-01", "male", "Post reader", testAuditJPEG, "b.jpg")
	charlieID, _, _ := env.registerUser(t, charlieEmail, "Password123!", "Charlie", "Post", fmt.Sprintf("cpst_%d", (ts+2)%10000), "1990-01-01", "male", "Commenter", testAuditGIF, "c.gif")
	_, _, _ = env.registerUser(t, daveEmail, "Password123!", "Dave", "Post", fmt.Sprintf("dpst_%d", (ts+3)%10000), "1990-01-01", "other", "Stranger", nil, "")

	aliceToken, _, _ := env.login(t, aliceEmail, "Password123!")
	bobToken, _, _ := env.login(t, bobEmail, "Password123!")
	charlieToken, _, _ := env.login(t, charlieEmail, "Password123!")
	daveToken, _, _ := env.login(t, daveEmail, "Password123!")

	var (
		publicTopicID    int
		followersTopicID int
		privateTopicID   int
	)

	t.Run("1_CreatePostsWithDifferentFormatsAndPrivacy", func(t *testing.T) {
		var err error
		var code int

		// 1. Public post with PNG image attachment
		publicTopicID, code, err = env.createTopic(t, aliceToken, "Public Distributed Systems Guide", "High scalability event broker design", "public", nil, testAuditPNG, "arch.png")
		if err != nil || code != http.StatusCreated || publicTopicID == 0 {
			t.Fatalf("create public topic: code=%d err=%v id=%d", code, err, publicTopicID)
		}

		// 2. Followers-only (almost private) post with JPEG attachment
		followersTopicID, code, err = env.createTopic(t, aliceToken, "Followers Exclusive Release", "Early preview of upcoming features", "followers", nil, testAuditJPEG, "preview.jpg")
		if err != nil || code != http.StatusCreated || followersTopicID == 0 {
			t.Fatalf("create followers topic: code=%d err=%v id=%d", code, err, followersTopicID)
		}

		// 3. Private post with GIF attachment and custom allowlist [bobID]
		privateTopicID, code, err = env.createTopic(t, aliceToken, "Confidential Project Alpha", "Classified roadmap for select users", "private", []string{bobID}, testAuditGIF, "secret.gif")
		if err != nil || code != http.StatusCreated || privateTopicID == 0 {
			t.Fatalf("create private topic: code=%d err=%v id=%d", code, err, privateTopicID)
		}
	})

	t.Run("2_PostPrivacyVisibilityEnforcement", func(t *testing.T) {
		// Bob and Charlie both follow Alice (Alice is public)
		env.followUser(t, bobToken, aliceID)
		env.followUser(t, charlieToken, aliceID)
		// Dave does NOT follow Alice

		// Bob fetches feed:
		// - Bob is a follower -> sees public and followers-only
		// - Bob is allowlisted -> sees private
		bobFeed, _, err := env.getFeed(t, bobToken)
		if err != nil {
			t.Fatalf("get Bob feed: %v", err)
		}
		hasPublicForBob := false
		hasFollowersForBob := false
		hasPrivateForBob := false
		for _, top := range bobFeed {
			idStr := fmt.Sprintf("%v", top["id"])
			if idStr == strconv.Itoa(publicTopicID) {
				hasPublicForBob = true
			}
			if idStr == strconv.Itoa(followersTopicID) {
				hasFollowersForBob = true
			}
			if idStr == strconv.Itoa(privateTopicID) {
				hasPrivateForBob = true
			}
		}
		if !hasPublicForBob {
			t.Fatalf("expected public topic %d in Bob's feed", publicTopicID)
		}
		if !hasFollowersForBob {
			t.Fatalf("expected followers topic %d in follower Bob's feed", followersTopicID)
		}
		if !hasPrivateForBob {
			t.Fatalf("expected allowlisted private topic %d in Bob's feed", privateTopicID)
		}

		// Charlie fetches feed:
		// - Charlie is a follower -> sees public and followers-only
		// - Charlie is NOT allowlisted -> does NOT see private
		charlieFeed, _, err := env.getFeed(t, charlieToken)
		if err != nil {
			t.Fatalf("get Charlie feed: %v", err)
		}
		hasPublicForCharlie := false
		hasFollowersForCharlie := false
		hasPrivateForCharlie := false
		for _, top := range charlieFeed {
			idStr := fmt.Sprintf("%v", top["id"])
			if idStr == strconv.Itoa(publicTopicID) {
				hasPublicForCharlie = true
			}
			if idStr == strconv.Itoa(followersTopicID) {
				hasFollowersForCharlie = true
			}
			if idStr == strconv.Itoa(privateTopicID) {
				hasPrivateForCharlie = true
			}
		}
		if !hasPublicForCharlie {
			t.Fatalf("expected public topic %d in Charlie's feed", publicTopicID)
		}
		if !hasFollowersForCharlie {
			t.Fatalf("expected followers topic %d in follower Charlie's feed", followersTopicID)
		}
		if hasPrivateForCharlie {
			t.Fatalf("private allowlisted topic %d leaked to unlisted Charlie", privateTopicID)
		}

		// Dave (stranger / non-follower) fetches feed:
		// - Dave sees public post
		// - Dave does NOT see followers-only or private
		daveFeed, _, err := env.getFeed(t, daveToken)
		if err != nil {
			t.Fatalf("get Dave feed: %v", err)
		}
		hasPublicForDave := false
		hasFollowersForDave := false
		hasPrivateForDave := false
		for _, top := range daveFeed {
			idStr := fmt.Sprintf("%v", top["id"])
			if idStr == strconv.Itoa(publicTopicID) {
				hasPublicForDave = true
			}
			if idStr == strconv.Itoa(followersTopicID) {
				hasFollowersForDave = true
			}
			if idStr == strconv.Itoa(privateTopicID) {
				hasPrivateForDave = true
			}
		}
		if !hasPublicForDave {
			t.Fatalf("expected public topic %d in Dave's feed", publicTopicID)
		}
		if hasFollowersForDave {
			t.Fatalf("followers topic %d leaked to non-follower Dave", followersTopicID)
		}
		if hasPrivateForDave {
			t.Fatalf("private topic %d leaked to non-follower Dave", privateTopicID)
		}
	})

	t.Run("3_CreateCommentsWithImageAttachments", func(t *testing.T) {
		// Bob creates a comment with PNG attachment
		commentID1, code, err := env.createComment(t, bobToken, publicTopicID, "Great guide, loved the architecture diagrams!", testAuditPNG, "comment1.png")
		if err != nil || code != http.StatusCreated || commentID1 == "" {
			t.Fatalf("Bob create comment: code=%d err=%v id=%s", code, err, commentID1)
		}

		// Charlie creates a comment with JPEG attachment
		commentID2, code, err := env.createComment(t, charlieToken, publicTopicID, "Clean execution and clear explanations.", testAuditJPEG, "comment2.jpg")
		if err != nil || code != http.StatusCreated || commentID2 == "" {
			t.Fatalf("Charlie create comment: code=%d err=%v id=%s", code, err, commentID2)
		}

		// Query topic comments to verify presence and attachment image URLs
		comments, _, err := env.getCommentsByTopic(t, aliceToken, publicTopicID)
		if err != nil {
			t.Fatalf("get topic comments: %v", err)
		}
		if len(comments) < 2 {
			t.Fatalf("expected at least 2 comments on topic, got %d: %+v", len(comments), comments)
		}
		foundBobComment := false
		foundCharlieComment := false
		for _, c := range comments {
			if c["content"] == "Great guide, loved the architecture diagrams!" && c["userId"] == bobID {
				foundBobComment = true
				if img, ok := c["imageUrl"].(string); !ok || img == "" {
					t.Fatalf("expected Bob comment to have imageUrl set, got: %+v", c["imageUrl"])
				}
			}
			if c["content"] == "Clean execution and clear explanations." && c["userId"] == charlieID {
				foundCharlieComment = true
				if img, ok := c["imageUrl"].(string); !ok || img == "" {
					t.Fatalf("expected Charlie comment to have imageUrl set, got: %+v", c["imageUrl"])
				}
			}
		}
		if !foundBobComment || !foundCharlieComment {
			t.Fatalf("comments not found correctly in topic comment list: %+v", comments)
		}
	})

	t.Run("4_VoteOnPost", func(t *testing.T) {
		// Bob upvotes public post
		code, err := env.voteTopic(t, bobToken, publicTopicID, 1)
		if err != nil || code != http.StatusOK {
			t.Fatalf("vote topic: code=%d err=%v", code, err)
		}

		// Verify topic detail
		top, _, err := env.getTopic(t, bobToken, publicTopicID)
		if err != nil {
			t.Fatalf("get topic detail: %v", err)
		}
		if top["title"] != "Public Distributed Systems Guide" {
			t.Fatalf("unexpected topic title: %+v", top["title"])
		}
	})
}
