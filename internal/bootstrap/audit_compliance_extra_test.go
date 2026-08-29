package bootstrap

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"social-network/internal/core/realtime"
)

func TestAuditCompliance_Extra(t *testing.T) {
	env := setupAuditEnv(t)
	ts := time.Now().UnixNano()

	// Register generic users once to save bcrypt -race cost
	u1ID, _, _ := env.registerUser(t, fmt.Sprintf("u1_%d@test.com", ts), "Pass123!", "U1", "Test", "u1", "1990-01-01", "male", "Bio", nil, "")
	u2ID, _, _ := env.registerUser(t, fmt.Sprintf("u2_%d@test.com", ts), "Pass123!", "U2", "Test", "u2", "1990-01-01", "male", "Bio", nil, "")
	u3ID, _, _ := env.registerUser(t, fmt.Sprintf("u3_%d@test.com", ts), "Pass123!", "U3", "Test", "u3", "1990-01-01", "male", "Bio", nil, "")

	t1, _, _ := env.login(t, fmt.Sprintf("u1_%d@test.com", ts), "Pass123!")
	t2, _, _ := env.login(t, fmt.Sprintf("u2_%d@test.com", ts), "Pass123!")
	t3, _, _ := env.login(t, fmt.Sprintf("u3_%d@test.com", ts), "Pass123!")

	t.Run("DeclineFollow", func(t *testing.T) {
		env.togglePrivacy(t, t2, true)
		env.followUser(t, t1, u2ID)
		statusCode, _ := env.declineFollow(t, t2, u1ID)
		if statusCode != 200 {
			t.Fatalf("expected 200, got %d", statusCode)
		}
		reqs2, _, _ := env.getPendingFollowRequests(t, t2)
		for _, req := range reqs2 {
			if fmt.Sprintf("%v", req["id"]) == u1ID {
				t.Fatalf("expected follow request to be declined")
			}
		}
	})

	t.Run("GroupDeclineFlows", func(t *testing.T) {
		env.togglePrivacy(t, t1, false)
		env.followUser(t, t2, u1ID)
		groupID, _, _ := env.createGroup(t, t1, "Test Group", "Desc")
		env.inviteGroupMember(t, t1, groupID, u2ID)
		status, _ := env.respondGroupInvite(t, t2, groupID, "decline")
		if status != 200 {
			t.Fatalf("expected 200, got %d", status)
		}
		env.requestGroupJoin(t, t3, groupID)
		reqs, _, _ := env.getPendingGroupJoinRequests(t, t1, groupID)
		if len(reqs) > 0 {
			status, _ = env.respondGroupJoin(t, t1, fmt.Sprintf("%v", reqs[0]["id"]), "decline")
			if status != 200 {
				t.Fatalf("expected 200, got %d", status)
			}
		}
	})

	t.Run("FollowedPublicVisibility", func(t *testing.T) {
		env.togglePrivacy(t, t2, false)
		env.followUser(t, t1, u2ID)
		topicID, _, _ := env.createTopic(t, t2, "Public Post", "content", "public", nil, nil, "")
		feed, _, _ := env.getFeed(t, t1)
		found := false
		for _, post := range feed {
			if fmt.Sprintf("%v", post["id"]) == fmt.Sprintf("%d", topicID) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("public post from followed user not in feed")
		}
	})

	t.Run("UserTopicsAndFollowersLists", func(t *testing.T) {
		env.togglePrivacy(t, t2, false)
		env.followUser(t, t1, u2ID)
		topicID, _, _ := env.createTopic(t, t2, "Topic 2", "content", "public", nil, nil, "")
		topics, _, _ := getUserTopicsExtra(env, t, t1, u2ID)
		found := false
		for _, topic := range topics {
			if fmt.Sprintf("%v", topic["id"]) == fmt.Sprintf("%d", topicID) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected topic in topics list")
		}
		followers, _, _ := env.getFollowers(t, t1, u2ID)
		foundFollower := false
		for _, f := range followers {
			if fmt.Sprintf("%v", f["id"]) == u1ID {
				foundFollower = true
				break
			}
		}
		if !foundFollower {
			t.Fatalf("expected follower in list")
		}
	})

	t.Run("CommentGIFUpload", func(t *testing.T) {
		topicID, _, _ := env.createTopic(t, t1, "GIF Topic", "content", "public", nil, nil, "")
		_, status, _ := env.createComment(t, t1, topicID, "nice gif", testAuditGIF, "test.gif")
		if status != 201 {
			t.Fatalf("expected 201, got %d", status)
		}
		comments, _, _ := env.getCommentsByTopic(t, t1, topicID)
		found := false
		for _, c := range comments {
			if c["imageUrl"] != "" || c["imagePath"] != "" {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected imagePath")
		}
	})

	t.Run("NonCreatorGroupInvite", func(t *testing.T) {
		env.togglePrivacy(t, t1, false)
		env.followUser(t, t2, u1ID)
		groupID, _, _ := env.createGroup(t, t1, "Test Group 2", "Desc")
		env.inviteGroupMember(t, t1, groupID, u2ID)
		env.respondGroupInvite(t, t2, groupID, "accept")

		env.togglePrivacy(t, t2, false)
		env.followUser(t, t3, u2ID)

		_, status, _ := env.inviteGroupMember(t, t2, groupID, u3ID)
		if status != 201 && status != 200 {
			t.Fatalf("expected 201 for non-creator invite, got %d", status)
		}
	})

	t.Run("PrivateChatIsolation", func(t *testing.T) {
		env.togglePrivacy(t, t1, false)
		env.togglePrivacy(t, t2, false)
		env.togglePrivacy(t, t3, false)
		env.followUser(t, t1, u2ID)
		env.followUser(t, t2, u1ID)
		env.followUser(t, t3, u1ID)
		env.followUser(t, t3, u2ID)

		chatID, _, _ := env.startChat(t, t1, u2ID)
		connA := env.connectWS(t, t1)
		defer connA.Close()
		connC := env.connectWS(t, t3)
		defer connC.Close()

		openPayload, _ := json.Marshal(realtime.ChatOpenClosePayload{ChatID: chatID})
		sendAuditWSEnvelope(t, connA, realtime.Envelope{Type: realtime.TypeChatOpen, Payload: openPayload})

		msgPayload, _ := json.Marshal(realtime.SendPayload{ChatID: chatID, Content: "Hello B from A"})
		sendAuditWSEnvelope(t, connA, realtime.Envelope{Type: realtime.TypeChatMessage, Payload: msgPayload})

		connC.SetReadDeadline(time.Now().Add(1 * time.Second))
		var envelope realtime.Envelope
		for {
			_, msg, err := connC.ReadMessage()
			if err != nil {
				break
			}
			if err := json.Unmarshal(msg, &envelope); err == nil && envelope.Type == realtime.TypeChatMessage {
				t.Fatalf("user C received chat message between A and B")
			}
		}
	})
}

func getUserTopicsExtra(env *auditTestEnv, t *testing.T, token, userID string) ([]map[string]any, int, error) {
	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/topics/user?userId=%s", env.api, userID), nil)
	if token != "" {
		req.AddCookie(&http.Cookie{Name: "access_token", Value: token})
	}
	resp, err := env.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	var result struct {
		Data struct {
			Data []map[string]any `json:"data"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, resp.StatusCode, err
	}
	return result.Data.Data, resp.StatusCode, nil
}
