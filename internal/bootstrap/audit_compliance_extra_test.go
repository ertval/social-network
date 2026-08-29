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

	t.Run("DeclineFollow", func(t *testing.T) {
		u1ID, _, _ := env.registerUser(t, fmt.Sprintf("u1_%d@test.com", ts), "Pass123!", "U1", "Test", "u1", "1990-01-01", "male", "Bio", nil, "")
		u2ID, _, _ := env.registerUser(t, fmt.Sprintf("u2_%d@test.com", ts), "Pass123!", "U2", "Test", "u2", "1990-01-01", "male", "Bio", nil, "")
		t1, _, _ := env.login(t, fmt.Sprintf("u1_%d@test.com", ts), "Pass123!")
		t2, _, _ := env.login(t, fmt.Sprintf("u2_%d@test.com", ts), "Pass123!")
		env.togglePrivacy(t, t2, true)
		env.followUser(t, t1, u2ID)
		statusCode, _ := env.declineFollow(t, t2, u1ID)
		if statusCode != 200 {
			t.Fatalf("expected 200, got %d", statusCode)
		}
	})

	t.Run("GroupDeclineFlows", func(t *testing.T) {
		creator, _, _ := env.registerUser(t, fmt.Sprintf("gc_%d@test.com", ts), "Pass123!", "GC", "Test", "gc", "1990-01-01", "male", "Bio", nil, "")
		m1, _, _ := env.registerUser(t, fmt.Sprintf("gm1_%d@test.com", ts), "Pass123!", "GM1", "Test", "gm1", "1990-01-01", "male", "Bio", nil, "")
		_, _, _ = env.registerUser(t, fmt.Sprintf("gm2_%d@test.com", ts), "Pass123!", "GM2", "Test", "gm2", "1990-01-01", "male", "Bio", nil, "")
		tc, _, _ := env.login(t, fmt.Sprintf("gc_%d@test.com", ts), "Pass123!")
		tm1, _, _ := env.login(t, fmt.Sprintf("gm1_%d@test.com", ts), "Pass123!")
		tm2, _, _ := env.login(t, fmt.Sprintf("gm2_%d@test.com", ts), "Pass123!")
		env.togglePrivacy(t, tc, false)
		env.followUser(t, tm1, creator)
		groupID, _, _ := env.createGroup(t, tc, "Test Group", "Desc")
		env.inviteGroupMember(t, tc, groupID, m1)
		status, _ := env.respondGroupInvite(t, tm1, groupID, "decline")
		if status != 200 {
			t.Fatalf("expected 200, got %d", status)
		}
		env.requestGroupJoin(t, tm2, groupID)
		reqs, _, _ := env.getPendingGroupJoinRequests(t, tc, groupID)
		status, _ = env.respondGroupJoin(t, tc, fmt.Sprintf("%v", reqs[0]["id"]), "decline")
		if status != 200 {
			t.Fatalf("expected 200, got %d", status)
		}
	})

	t.Run("FollowedPublicVisibility", func(t *testing.T) {
		_, _, _ = env.registerUser(t, fmt.Sprintf("fp1_%d@test.com", ts), "Pass123!", "FP1", "Test", "fp1", "1990-01-01", "male", "Bio", nil, "")
		u2ID, _, _ := env.registerUser(t, fmt.Sprintf("fp2_%d@test.com", ts), "Pass123!", "FP2", "Test", "fp2", "1990-01-01", "male", "Bio", nil, "")
		t1, _, _ := env.login(t, fmt.Sprintf("fp1_%d@test.com", ts), "Pass123!")
		t2, _, _ := env.login(t, fmt.Sprintf("fp2_%d@test.com", ts), "Pass123!")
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
		u1ID, _, _ := env.registerUser(t, fmt.Sprintf("l1_%d@test.com", ts), "Pass123!", "L1", "Test", "l1", "1990-01-01", "male", "Bio", nil, "")
		u2ID, _, _ := env.registerUser(t, fmt.Sprintf("l2_%d@test.com", ts), "Pass123!", "L2", "Test", "l2", "1990-01-01", "male", "Bio", nil, "")
		t1, _, _ := env.login(t, fmt.Sprintf("l1_%d@test.com", ts), "Pass123!")
		t2, _, _ := env.login(t, fmt.Sprintf("l2_%d@test.com", ts), "Pass123!")
		env.togglePrivacy(t, t2, false)
		env.followUser(t, t1, u2ID)

		// create a public topic
		topicID, code, err := env.createTopic(t, t2, "Topic 1", "content", "public", nil, nil, "")
		if err != nil || code != 201 {
			t.Fatalf("create topic failed code=%d err=%v", code, err)
		}
		_ = topicID

		topics, _, _ := getUserTopicsExtra(env, t, t1, u2ID)
		if len(topics) != 1 {
			t.Fatalf("expected 1 topic, got %d", len(topics))
		}

		followers, _, _ := env.getFollowers(t, t1, u2ID)
		if len(followers) != 1 || followers[0]["id"] != u1ID {
			t.Fatalf("expected 1 follower, got %d", len(followers))
		}
	})

	t.Run("CommentGIFUpload", func(t *testing.T) {
		_, _, _ = env.registerUser(t, fmt.Sprintf("gif_%d@test.com", ts), "Pass123!", "GIF", "Test", "gif", "1990-01-01", "male", "Bio", nil, "")
		t1, _, _ := env.login(t, fmt.Sprintf("gif_%d@test.com", ts), "Pass123!")
		topicID, _, _ := env.createTopic(t, t1, "GIF Topic", "content", "public", nil, nil, "")
		_, status, _ := env.createComment(t, t1, topicID, "nice gif", testAuditGIF, "test.gif")
		if status != 201 {
			t.Fatalf("expected 201, got %d", status)
		}

		comments, _, _ := env.getCommentsByTopic(t, t1, topicID)
		if len(comments) != 1 {
			t.Fatalf("expected 1 comment, got %d", len(comments))
		}
		if comments[0]["imageUrl"] == "" && comments[0]["imagePath"] == "" {
			t.Fatalf("expected imagePath, got empty (comment: %v)", comments[0])
		}
	})

	t.Run("NonCreatorGroupInvite", func(t *testing.T) {
		creator, _, _ := env.registerUser(t, fmt.Sprintf("nc1_%d@test.com", ts), "Pass123!", "NC1", "Test", "nc1", "1990-01-01", "male", "Bio", nil, "")
		m1ID, _, _ := env.registerUser(t, fmt.Sprintf("nc2_%d@test.com", ts), "Pass123!", "NC2", "Test", "nc2", "1990-01-01", "male", "Bio", nil, "")
		m2ID, _, _ := env.registerUser(t, fmt.Sprintf("nc3_%d@test.com", ts), "Pass123!", "NC3", "Test", "nc3", "1990-01-01", "male", "Bio", nil, "")
		tc, _, _ := env.login(t, fmt.Sprintf("nc1_%d@test.com", ts), "Pass123!")
		tm1, _, _ := env.login(t, fmt.Sprintf("nc2_%d@test.com", ts), "Pass123!")

		env.togglePrivacy(t, tc, false)
		env.followUser(t, tm1, creator)

		groupID, _, _ := env.createGroup(t, tc, "Test Group", "Desc")
		env.inviteGroupMember(t, tc, groupID, m1ID)
		env.respondGroupInvite(t, tm1, groupID, "accept")

		tm2, _, _ := env.login(t, fmt.Sprintf("nc3_%d@test.com", ts), "Pass123!")
		env.togglePrivacy(t, tm1, false)
		env.followUser(t, tm2, m1ID)

		_, status, _ := env.inviteGroupMember(t, tm1, groupID, m2ID)
		if status != 201 && status != 200 {
			t.Fatalf("expected 201 for non-creator invite, got %d", status)
		}
	})

	t.Run("PrivateChatIsolation", func(t *testing.T) {
		uA, _, _ := env.registerUser(t, fmt.Sprintf("pcA_%d@test.com", ts), "Pass123!", "A", "Test", "pca", "1990-01-01", "male", "Bio", nil, "")
		uB, _, _ := env.registerUser(t, fmt.Sprintf("pcB_%d@test.com", ts), "Pass123!", "B", "Test", "pcb", "1990-01-01", "male", "Bio", nil, "")
		_, _, _ = env.registerUser(t, fmt.Sprintf("pcC_%d@test.com", ts), "Pass123!", "C", "Test", "pcc", "1990-01-01", "male", "Bio", nil, "")

		tA, _, _ := env.login(t, fmt.Sprintf("pcA_%d@test.com", ts), "Pass123!")
		tB, _, _ := env.login(t, fmt.Sprintf("pcB_%d@test.com", ts), "Pass123!")
		tC, _, _ := env.login(t, fmt.Sprintf("pcC_%d@test.com", ts), "Pass123!")

		env.togglePrivacy(t, tA, false)
		env.togglePrivacy(t, tB, false)
		env.togglePrivacy(t, tC, false)
		env.followUser(t, tA, uB)
		env.followUser(t, tB, uA)
		env.followUser(t, tC, uA)
		env.followUser(t, tC, uB)

		chatID, _, _ := env.startChat(t, tA, uB)
		connA := env.connectWS(t, tA)
		defer connA.Close()
		connC := env.connectWS(t, tC)
		defer connC.Close()

		openPayload, _ := json.Marshal(realtime.ChatOpenClosePayload{ChatID: chatID})
		sendAuditWSEnvelope(t, connA, realtime.Envelope{Type: realtime.TypeChatOpen, Payload: openPayload})

		msgPayload, _ := json.Marshal(realtime.SendPayload{ChatID: chatID, Content: "Hello B from A"})
		sendAuditWSEnvelope(t, connA, realtime.Envelope{Type: realtime.TypeChatMessage, Payload: msgPayload})

		connC.SetReadDeadline(time.Now().Add(1 * time.Second))
		var env realtime.Envelope
		for {
			_, msg, err := connC.ReadMessage()
			if err != nil {
				break // timed out, good!
			}
			if err := json.Unmarshal(msg, &env); err == nil && env.Type == realtime.TypeChatMessage {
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
