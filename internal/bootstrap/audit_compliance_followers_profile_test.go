package bootstrap

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

// TestAuditCompliance_FollowersAndProfile tests all audit checklist criteria for:
// - Follow public user (immediate follow without approval).
// - Follow private user (request -> pending -> accept).
// - Profile visibility matrix (own, followed private, non-followed private, followed public, non-followed public).
// - Switching between public and private profile.
// - Unfollowing a user and immediate severance of access.
func TestAuditCompliance_FollowersAndProfile(t *testing.T) {
	t.Parallel()

	env := setupAuditEnv(t)
	ts := time.Now().UnixNano()

	aliceEmail := fmt.Sprintf("alice_fol_%d@audit.test", ts)
	bobEmail := fmt.Sprintf("bob_fol_%d@audit.test", ts)
	charlieEmail := fmt.Sprintf("charlie_fol_%d@audit.test", ts)
	daveEmail := fmt.Sprintf("dave_fol_%d@audit.test", ts)

	aliceID, _, _ := env.registerUser(t, aliceEmail, "Password123!", "Alice", "Follow", fmt.Sprintf("afol_%d", ts%10000), "1994-01-01", "female", "Alice bio", testAuditPNG, "a.png")
	bobID, _, _ := env.registerUser(t, bobEmail, "Password123!", "Bob", "Follow", fmt.Sprintf("bfol_%d", (ts+1)%10000), "1993-02-02", "male", "Bob bio", testAuditJPEG, "b.jpg")
	charlieID, _, _ := env.registerUser(t, charlieEmail, "Password123!", "Charlie", "Follow", fmt.Sprintf("cfol_%d", (ts+2)%10000), "1992-03-03", "male", "Charlie bio", testAuditGIF, "c.gif")
	daveID, _, _ := env.registerUser(t, daveEmail, "Password123!", "Dave", "Follow", fmt.Sprintf("dfol_%d", (ts+3)%10000), "1991-04-04", "male", "Dave bio", nil, "")

	aliceToken, _, _ := env.login(t, aliceEmail, "Password123!")
	bobToken, _, _ := env.login(t, bobEmail, "Password123!")
	charlieToken, _, _ := env.login(t, charlieEmail, "Password123!")

	t.Run("1_FollowPublicUserInstant", func(t *testing.T) {
		// Charlie follows public Dave -> instant follow
		status, code, err := env.followUser(t, charlieToken, daveID)
		if err != nil || code != http.StatusOK || status != "following" {
			t.Fatalf("follow public Dave: status=%s code=%d err=%v", status, code, err)
		}

		// Verify Charlie in Dave's followers
		followers, _, err := env.getFollowers(t, charlieToken, daveID)
		if err != nil {
			t.Fatalf("get Dave followers: %v", err)
		}
		foundCharlie := false
		for _, f := range followers {
			if f["id"] == charlieID {
				foundCharlie = true
				break
			}
		}
		if !foundCharlie {
			t.Fatalf("expected Charlie in Dave's followers: %+v", followers)
		}
	})

	t.Run("2_FollowPrivateUserRequestAndAccept", func(t *testing.T) {
		// Alice sets profile to private
		code, err := env.togglePrivacy(t, aliceToken, true)
		if err != nil || code != http.StatusOK {
			t.Fatalf("toggle Alice private: code=%d err=%v", code, err)
		}

		// Bob tries to follow Alice -> status 'pending'
		status, code, err := env.followUser(t, bobToken, aliceID)
		if err != nil || code != http.StatusOK || status != "pending" {
			t.Fatalf("follow private Alice: status=%s code=%d err=%v", status, code, err)
		}

		// Alice checks pending requests
		pending, _, err := env.getPendingFollowRequests(t, aliceToken)
		if err != nil {
			t.Fatalf("get Alice pending requests: %v", err)
		}
		foundReq := false
		for _, req := range pending {
			if req["requesterId"] == bobID {
				foundReq = true
				break
			}
		}
		if !foundReq {
			t.Fatalf("Bob's follow request not found in Alice's pending: %+v", pending)
		}

		// Alice accepts Bob's request
		code, err = env.acceptFollow(t, aliceToken, bobID)
		if err != nil || code != http.StatusOK {
			t.Fatalf("accept Bob follow request: code=%d err=%v", code, err)
		}

		// Verify Bob in Alice's followers
		followers, _, err := env.getFollowers(t, aliceToken, aliceID)
		if err != nil {
			t.Fatalf("get Alice followers: %v", err)
		}
		foundBob := false
		for _, f := range followers {
			if f["id"] == bobID {
				foundBob = true
				break
			}
		}
		if !foundBob {
			t.Fatalf("expected Bob in Alice's followers after acceptance: %+v", followers)
		}
	})

	t.Run("3_ProfileVisibilityMatrix", func(t *testing.T) {
		// a) Own profile (Alice views Alice) -> Full profile details
		aliceOwn, _, err := env.getProfile(t, aliceToken, aliceID)
		if err != nil {
			t.Fatalf("Alice own profile: %v", err)
		}
		if aliceOwn["email"] != aliceEmail || aliceOwn["aboutMe"] != "Alice bio" {
			t.Fatalf("Alice own profile incomplete: %+v", aliceOwn)
		}

		// b) Followed private profile (Bob views Alice) -> Full profile details
		aliceByBob, _, err := env.getProfile(t, bobToken, aliceID)
		if err != nil {
			t.Fatalf("Bob views followed private Alice: %v", err)
		}
		if aliceByBob["email"] != aliceEmail || aliceByBob["aboutMe"] != "Alice bio" {
			t.Fatalf("followed private profile not fully visible to follower: %+v", aliceByBob)
		}

		// c) Non-followed private profile (Charlie views Alice) -> Redacted
		aliceByCharlie, _, err := env.getProfile(t, charlieToken, aliceID)
		if err != nil {
			t.Fatalf("Charlie views non-followed private Alice: %v", err)
		}
		if aliceByCharlie["email"] != nil && aliceByCharlie["email"] != "" {
			t.Fatalf("private profile leaked email to non-follower: %+v", aliceByCharlie)
		}
		if aliceByCharlie["aboutMe"] != nil && aliceByCharlie["aboutMe"] != "" {
			t.Fatalf("private profile leaked aboutMe to non-follower: %+v", aliceByCharlie)
		}

		// d) Non-followed public profile (Bob views public Dave) -> Full public profile
		daveByBob, _, err := env.getProfile(t, bobToken, daveID)
		if err != nil {
			t.Fatalf("Bob views public Dave: %v", err)
		}
		if daveByBob["email"] != daveEmail || daveByBob["aboutMe"] != "Dave bio" {
			t.Fatalf("public profile not visible to non-follower: %+v", daveByBob)
		}
	})

	t.Run("4_TogglePrivacyPublicAndPrivate", func(t *testing.T) {
		// Alice switches to public
		_, err := env.togglePrivacy(t, aliceToken, false)
		if err != nil {
			t.Fatalf("toggle Alice public: %v", err)
		}

		// Non-follower Charlie can now view Alice's full public profile
		aliceByCharlie, _, err := env.getProfile(t, charlieToken, aliceID)
		if err != nil {
			t.Fatalf("Charlie views public Alice: %v", err)
		}
		if aliceByCharlie["email"] != aliceEmail || aliceByCharlie["aboutMe"] != "Alice bio" {
			t.Fatalf("expected full profile after toggle to public: %+v", aliceByCharlie)
		}

		// Alice switches back to private
		_, err = env.togglePrivacy(t, aliceToken, true)
		if err != nil {
			t.Fatalf("toggle Alice private again: %v", err)
		}

		// Charlie's view is redacted again
		aliceByCharlieRedacted, _, err := env.getProfile(t, charlieToken, aliceID)
		if err != nil {
			t.Fatalf("Charlie views re-privatized Alice: %v", err)
		}
		if aliceByCharlieRedacted["email"] != nil && aliceByCharlieRedacted["email"] != "" {
			t.Fatalf("private profile leaked email after toggle back to private: %+v", aliceByCharlieRedacted)
		}
	})

	t.Run("5_UnfollowUserAndSeverAccess", func(t *testing.T) {
		// Bob unfollows private Alice
		code, err := env.unfollowUser(t, bobToken, aliceID)
		if err != nil || code != http.StatusOK {
			t.Fatalf("unfollow Alice: code=%d err=%v", code, err)
		}

		// Verify Bob is no longer in Alice's followers
		followers, _, err := env.getFollowers(t, aliceToken, aliceID)
		if err != nil {
			t.Fatalf("get Alice followers: %v", err)
		}
		for _, f := range followers {
			if f["id"] == bobID {
				t.Fatalf("Bob still found in Alice's followers after unfollow: %+v", followers)
			}
		}

		// Bob's view of Alice's private profile is now redacted
		aliceByBobUnfollowed, _, err := env.getProfile(t, bobToken, aliceID)
		if err != nil {
			t.Fatalf("Bob views unfollowed Alice: %v", err)
		}
		if aliceByBobUnfollowed["email"] != nil && aliceByBobUnfollowed["email"] != "" {
			t.Fatalf("unfollowed private profile leaked email to ex-follower: %+v", aliceByBobUnfollowed)
		}
	})
}
