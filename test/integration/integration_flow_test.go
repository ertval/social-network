package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"social-network/internal/bootstrap"
	"social-network/internal/config"
	"social-network/internal/core/realtime"
	coreserver "social-network/internal/core/server"
	"social-network/internal/pkg/path"
	"social-network/internal/platform/database"
	"social-network/internal/platform/eventbus"
)

// Valid 1x1 PNG bytes for avatar and topic/comment media uploads.
var testPNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d,
	0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89, 0x00, 0x00, 0x00,
	0x0a, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00, 0x00, 0x00, 0x00, 0x49,
	0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
}

type testEnv struct {
	db      database.DB
	app     *bootstrap.App
	srv     *coreserver.Server
	httpSrv *httptest.Server
	api     string
	wsURL   string
	client  *http.Client
}

func setupTestEnv(t *testing.T) *testEnv {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cfg := &config.ServerConfig{
		Host: "localhost",
		Port: "0",
		Database: config.DatabaseConfig{
			Driver:         "sqlite3",
			Path:           ":memory:",
			Pragma:         "_foreign_keys=on",
			MigrateOnStart: true,
		},
		SessionManager: config.SessionManagerConfig{
			DefaultExpiry:      24 * time.Hour,
			AccessCookieName:   "access_token",
			RefreshCookieName:  "refresh_token",
			CookiePath:         "/",
			SecureCookie:       false,
			HTTPOnlyCookie:     true,
			SameSite:           "Lax",
			MaxSessionsPerUser: 5,
			CleanupInterval:    3600,
			SessionIDLength:    32,
			EnablePersistence:  true,
		},
	}

	db, err := database.NewDB(database.Config{
		Driver: cfg.Database.Driver,
		Path:   cfg.Database.Path,
		Pragma: cfg.Database.Pragma,
	})
	if err != nil {
		t.Fatalf("new db: %v", err)
	}

	resolver := path.NewResolver()
	migrator := database.NewMigrator(db, resolver.GetPath("db/migrations"))
	if err := migrator.Up(ctx); err != nil {
		db.Close()
		t.Fatalf("migrations: %v", err)
	}

	app := bootstrap.Bootstrap(db, cfg, bootstrap.WithEventBus(eventbus.NewInMemoryBroker()))

	srv := coreserver.New(
		cfg,
		coreserver.WithAuth(app.SessionStore, cfg.SessionManager.AccessCookieName),
		coreserver.WithHandlers(&coreserver.AllHandlers{
			User:    app.User,
			Follow:  app.Follow,
			Chat:    app.Chat,
			Comment: app.Comment,
			Topic:   app.Topic,
			Group:   app.Group,
			Event:   app.Event,
			OAuth:   app.OAuth,
		}),
		coreserver.WithRealtime(app.Realtime.Hub, app.Realtime.Router, []string{"*"}),
	)

	httpSrv := httptest.NewServer(srv.Handler())

	t.Cleanup(func() {
		httpSrv.Close()
		db.Close()
	})

	api := httpSrv.URL + "/api/v1"
	wsURL := "ws" + strings.TrimPrefix(httpSrv.URL, "http") + "/api/v1/ws"

	client := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	return &testEnv{
		db:      db,
		app:     app,
		srv:     srv,
		httpSrv: httpSrv,
		api:     api,
		wsURL:   wsURL,
		client:  client,
	}
}

// TestIntegrationFlow_FullLifecycle runs a complete multi-user end-to-end flow:
// a) Register User Alice & User Bob (with full profile details, about me, avatar).
// b) Authenticate / session login for both users and verify profiles.
// c) Alice sets account to private; Bob sends follow request; Alice accepts follow request.
// d) Alice creates a topic (with image header); Bob fetches feed, views Alice's topic, upvotes it, and adds a comment.
// e) Alice creates a group; invites Bob; Bob accepts group invite; verify Bob is member.
// f) Alice creates an event in the group; Bob RSVPs ("Going"); verify attendees / RSVP list.
// g) Connected user chat message exchange between Alice and Bob via WebSocket and REST history.
func TestIntegrationFlow_FullLifecycle(t *testing.T) {
	env := setupTestEnv(t)
	ts := time.Now().UnixNano()

	aliceEmail := fmt.Sprintf("alice_%d@example.com", ts)
	aliceNick := fmt.Sprintf("alice_%d", ts%100000)
	bobEmail := fmt.Sprintf("bob_%d@example.com", ts)
	bobNick := fmt.Sprintf("bob_%d", (ts+1)%100000)

	var (
		aliceID    string
		bobID      string
		aliceToken string
		bobToken   string
		topicID    int
		groupID    string
		eventID    string
		goingOptID string
		chatID     string
	)

	// Step a: Register User Alice & User Bob with full profile details
	t.Run("a_RegisterUsers", func(t *testing.T) {
		aliceID = registerUserFull(t, env, aliceEmail, "Password123!", "Alice", "Smith", aliceNick, "1995-04-12", "female", "Software engineer and distributed systems fan", testPNG, "alice_avatar.png")
		if aliceID == "" {
			t.Fatal("expected non-empty aliceID")
		}
		t.Logf("Alice registered with ID: %s", aliceID)

		bobID = registerUserFull(t, env, bobEmail, "Password456!", "Bob", "Builder", bobNick, "1992-08-20", "male", "Frontend enthusiast and gopher", testPNG, "bob_avatar.png")
		if bobID == "" {
			t.Fatal("expected non-empty bobID")
		}
		t.Logf("Bob registered with ID: %s", bobID)
	})

	// Step b: Authenticate / session login for both users
	t.Run("b_LoginAndVerifySessions", func(t *testing.T) {
		aliceToken = loginFlowUser(t, env, aliceEmail, "Password123!")
		if aliceToken == "" {
			t.Fatal("expected non-empty aliceToken")
		}

		bobToken = loginFlowUser(t, env, bobEmail, "Password456!")
		if bobToken == "" {
			t.Fatal("expected non-empty bobToken")
		}

		aliceProfile := getMe(t, env, aliceToken)
		if aliceProfile["email"] != aliceEmail || aliceProfile["firstName"] != "Alice" || aliceProfile["aboutMe"] != "Software engineer and distributed systems fan" {
			t.Fatalf("unexpected alice profile: %+v", aliceProfile)
		}
		if avatar, ok := aliceProfile["avatarUrl"].(string); !ok || avatar == "" {
			t.Fatalf("expected alice avatarUrl to be set, got: %+v", aliceProfile["avatarUrl"])
		}

		bobProfile := getMe(t, env, bobToken)
		if bobProfile["email"] != bobEmail || bobProfile["firstName"] != "Bob" || bobProfile["aboutMe"] != "Frontend enthusiast and gopher" {
			t.Fatalf("unexpected bob profile: %+v", bobProfile)
		}
		if avatar, ok := bobProfile["avatarUrl"].(string); !ok || avatar == "" {
			t.Fatalf("expected bob avatarUrl to be set, got: %+v", bobProfile["avatarUrl"])
		}
	})

	// Step c: Alice sets account to private; Bob sends follow request; Alice accepts follow request
	t.Run("c_PrivacyAndFollowFlow", func(t *testing.T) {
		// Alice sets account to private
		togglePrivacy(t, env, aliceToken, true)
		aliceProfile := getMe(t, env, aliceToken)
		if isPub, ok := aliceProfile["isPublic"].(bool); !ok || isPub {
			t.Fatalf("expected Alice to be private, got isPublic=%v", aliceProfile["isPublic"])
		}

		// Bob sends follow request to private Alice
		status := followUser(t, env, bobToken, aliceID)
		if status != "pending" {
			t.Fatalf("expected follow status 'pending' for private user, got %q", status)
		}

		// Alice checks pending requests
		pending := getPendingFollowRequests(t, env, aliceToken)
		if len(pending) == 0 {
			t.Fatal("expected at least 1 pending follow request for Alice")
		}
		foundReq := false
		for _, req := range pending {
			if req["requesterId"] == bobID {
				foundReq = true
				break
			}
		}
		if !foundReq {
			t.Fatalf("did not find Bob's follow request in Alice's pending requests: %+v", pending)
		}

		// Alice accepts Bob's request
		acceptFollowRequest(t, env, aliceToken, bobID)

		// Alice also follows Bob (Bob is public, so it is direct)
		aliceFollowStatus := followUser(t, env, aliceToken, bobID)
		if aliceFollowStatus != "following" {
			t.Fatalf("expected alice follow status 'following', got %q", aliceFollowStatus)
		}

		// Verify Bob is in Alice's followers
		followers := getFollowers(t, env, aliceToken, aliceID)
		foundFollower := false
		for _, f := range followers {
			if f["id"] == bobID {
				foundFollower = true
				break
			}
		}
		if !foundFollower {
			t.Fatalf("expected Bob (%s) in Alice's followers list: %+v", bobID, followers)
		}

		// Verify Alice is in Bob's following list
		following := getFollowing(t, env, bobToken, bobID)
		foundFollowing := false
		for _, f := range following {
			if f["id"] == aliceID {
				foundFollowing = true
				break
			}
		}
		if !foundFollowing {
			t.Fatalf("expected Alice (%s) in Bob's following list: %+v", aliceID, following)
		}

		// Verify bidirectional connection
		if !checkAreConnected(t, env, bobToken, aliceID) {
			t.Fatal("expected Bob to be connected to Alice")
		}
		if !checkAreConnected(t, env, aliceToken, bobID) {
			t.Fatal("expected Alice to be connected to Bob")
		}
	})

	// Step d: Alice creates a topic (with image header); Bob fetches feed, views Alice's topic, upvotes it, and adds a comment
	t.Run("d_TopicCreationFeedVoteComment", func(t *testing.T) {
		topicID = createTopicFull(t, env, aliceToken, "Building High-Throughput Event Streams", "Here is how to design an efficient event broker in Go.", "public", testPNG, "header.png")
		if topicID == 0 {
			t.Fatal("expected valid topicID")
		}
		t.Logf("Alice created topic ID: %d", topicID)

		// Bob fetches feed
		feed := getFeed(t, env, bobToken)
		if len(feed) == 0 {
			t.Fatal("expected feed to contain topics")
		}
		var foundTopic map[string]any
		for _, top := range feed {
			if topIDStr, ok := top["id"].(string); ok && topIDStr == strconv.Itoa(topicID) {
				foundTopic = top
				break
			}
		}
		if foundTopic == nil {
			t.Fatalf("expected topic %d in Bob's feed, got feed: %+v", topicID, feed)
		}
		if foundTopic["title"] != "Building High-Throughput Event Streams" {
			t.Fatalf("unexpected topic title: %+v", foundTopic["title"])
		}

		// Bob views Alice's topic
		topDetail := getTopic(t, env, bobToken, topicID)
		if topDetail["title"] != "Building High-Throughput Event Streams" {
			t.Fatalf("unexpected topic detail title: %+v", topDetail["title"])
		}

		// Bob upvotes topic
		voteTopic(t, env, bobToken, topicID, 1)

		// Bob adds a comment to the topic
		commentID := createCommentFull(t, env, bobToken, topicID, "Phenomenal architecture! The channel patterns are clean.", testPNG, "comment.png")
		if commentID == "" {
			t.Fatal("expected valid commentID")
		}

		// Verify comment appears on topic
		comments := getCommentsByTopic(t, env, aliceToken, topicID)
		if len(comments) == 0 {
			t.Fatal("expected at least 1 comment on topic")
		}
		foundComment := false
		for _, c := range comments {
			if c["content"] == "Phenomenal architecture! The channel patterns are clean." && c["userId"] == bobID {
				foundComment = true
				break
			}
		}
		if !foundComment {
			t.Fatalf("Bob's comment not found in topic comments: %+v", comments)
		}
	})

	// Step e: Alice creates a group; invites Bob; Bob accepts group invite; verify Bob is member
	t.Run("e_GroupCreationInviteMembership", func(t *testing.T) {
		groupID = createGroup(t, env, aliceToken, "Go Distributed Systems Club", "A group for deep dives into concurrent systems")
		if groupID == "" {
			t.Fatal("expected valid groupID")
		}
		t.Logf("Alice created group ID: %s", groupID)

		// Alice invites Bob
		invID := inviteGroupMember(t, env, aliceToken, groupID, bobID)
		if invID == "" {
			t.Fatal("expected valid invitation ID")
		}

		// Bob checks pending invitations
		pendingInvs := getPendingGroupInvitations(t, env, bobToken)
		foundInv := false
		for _, inv := range pendingInvs {
			if gBrief, ok := inv["group"].(map[string]any); ok && gBrief["id"] == groupID {
				foundInv = true
				break
			}
		}
		if !foundInv {
			t.Fatalf("expected invitation for group %s in Bob's pending invitations: %+v", groupID, pendingInvs)
		}

		// Bob accepts invitation
		respondGroupInvitation(t, env, bobToken, groupID, true)

		// Verify group members list contains both Alice and Bob
		members := getGroupMembers(t, env, bobToken, groupID)
		if len(members) < 2 {
			t.Fatalf("expected at least 2 group members, got %d: %+v", len(members), members)
		}
		hasAlice := false
		hasBob := false
		for _, m := range members {
			if m["userId"] == aliceID {
				hasAlice = true
			}
			if m["userId"] == bobID {
				hasBob = true
			}
		}
		if !hasAlice || !hasBob {
			t.Fatalf("expected both Alice (%v) and Bob (%v) in group members: %+v", hasAlice, hasBob, members)
		}
	})

	// Step f: Alice creates an event in the group; Bob RSVPs ("Going"); verify attendees / RSVP list
	t.Run("f_GroupEventCreationAndRSVP", func(t *testing.T) {
		eventDate := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
		options := []string{"Going", "Not Going"}

		var opts []map[string]any
		eventID, opts = createEvent(t, env, aliceToken, groupID, "Concurrent Go Hackathon", "Building real-time WebSockets together", eventDate, options)
		if eventID == "" {
			t.Fatal("expected valid eventID")
		}
		if len(opts) != 2 {
			t.Fatalf("expected 2 options, got %d: %+v", len(opts), opts)
		}

		for _, opt := range opts {
			if opt["label"] == "Going" {
				goingOptID = fmt.Sprintf("%v", opt["id"])
				break
			}
		}
		if goingOptID == "" {
			t.Fatalf("could not find 'Going' option ID in options: %+v", opts)
		}

		// Bob RSVPs "Going"
		respondToEvent(t, env, bobToken, eventID, goingOptID)

		// Verify RSVP list
		rsvps := listEventRSVPs(t, env, aliceToken, eventID)
		if len(rsvps) == 0 {
			t.Fatal("expected non-empty RSVP options list")
		}

		foundBobRSVP := false
		for _, optResp := range rsvps {
			if fmt.Sprintf("%v", optResp["optionId"]) == goingOptID {
				if users, ok := optResp["users"].([]any); ok {
					for _, u := range users {
						if uMap, ok := u.(map[string]any); ok && uMap["id"] == bobID {
							foundBobRSVP = true
							break
						}
					}
				}
			}
		}
		if !foundBobRSVP {
			t.Fatalf("expected Bob in 'Going' RSVP list for event %s: %+v", eventID, rsvps)
		}
	})

	// Step g: Connected user chat message exchange between Alice and Bob via WebSocket
	t.Run("g_RealtimeChatExchange", func(t *testing.T) {
		// Alice starts private chat with Bob
		chatID = startChat(t, env, aliceToken, bobID)
		if chatID == "" {
			t.Fatal("expected valid chatID")
		}
		t.Logf("Started chat ID: %s", chatID)

		// Connect WebSocket for Alice and Bob
		aliceWS := connectWS(t, env, aliceToken)
		defer aliceWS.Close()
		bobWS := connectWS(t, env, bobToken)
		defer bobWS.Close()

		// Give connections a moment to register on the hub
		time.Sleep(100 * time.Millisecond)

		// Both Alice and Bob open the chat
		openPayload, _ := json.Marshal(realtime.ChatOpenClosePayload{ChatID: chatID})
		sendWSEnvelope(t, aliceWS, realtime.Envelope{Type: realtime.TypeChatOpen, Payload: openPayload})
		sendWSEnvelope(t, bobWS, realtime.Envelope{Type: realtime.TypeChatOpen, Payload: openPayload})

		time.Sleep(50 * time.Millisecond)

		// Alice sends message to Bob over WebSocket
		aliceMsgContent := "Hey Bob! Welcome to the Go Distributed Systems Club!"
		sendPayload, _ := json.Marshal(realtime.SendPayload{
			ChatID:          chatID,
			Content:         aliceMsgContent,
			ClientMessageID: "client-msg-1",
		})
		sendWSEnvelope(t, aliceWS, realtime.Envelope{
			Type:      realtime.TypeChatSend,
			RequestID: "req-alice-1",
			Payload:   sendPayload,
		})

		// Bob should receive Alice's message
		bobEnv := readWSMessageOfType(t, bobWS, realtime.TypeChatMessage, 3*time.Second)
		var bobReceivedMsg realtime.Message
		if err := json.Unmarshal(bobEnv.Payload, &bobReceivedMsg); err != nil {
			t.Fatalf("unmarshal bob received message: %v", err)
		}
		if bobReceivedMsg.SenderID != aliceID || bobReceivedMsg.Content != aliceMsgContent {
			t.Fatalf("unexpected message received by Bob: %+v", bobReceivedMsg)
		}

		// Alice also receives echo of own message
		aliceEchoEnv := readWSMessageOfType(t, aliceWS, realtime.TypeChatMessage, 3*time.Second)
		var aliceEchoMsg realtime.Message
		if err := json.Unmarshal(aliceEchoEnv.Payload, &aliceEchoMsg); err != nil {
			t.Fatalf("unmarshal alice echo message: %v", err)
		}
		if aliceEchoMsg.SenderID != aliceID || aliceEchoMsg.Content != aliceMsgContent {
			t.Fatalf("unexpected echo received by Alice: %+v", aliceEchoMsg)
		}

		// Bob replies to Alice over WebSocket
		bobMsgContent := "Thanks Alice! Looking forward to the hackathon."
		sendReplyPayload, _ := json.Marshal(realtime.SendPayload{
			ChatID:          chatID,
			Content:         bobMsgContent,
			ClientMessageID: "client-msg-2",
		})
		sendWSEnvelope(t, bobWS, realtime.Envelope{
			Type:      realtime.TypeChatSend,
			RequestID: "req-bob-1",
			Payload:   sendReplyPayload,
		})

		// Alice should receive Bob's reply
		aliceEnv2 := readWSMessageOfType(t, aliceWS, realtime.TypeChatMessage, 3*time.Second)
		var aliceReceivedMsg realtime.Message
		if err := json.Unmarshal(aliceEnv2.Payload, &aliceReceivedMsg); err != nil {
			t.Fatalf("unmarshal alice received message: %v", err)
		}
		if aliceReceivedMsg.SenderID != bobID || aliceReceivedMsg.Content != bobMsgContent {
			t.Fatalf("unexpected reply received by Alice: %+v", aliceReceivedMsg)
		}

		// Bob also receives echo of own reply
		bobEchoEnv := readWSMessageOfType(t, bobWS, realtime.TypeChatMessage, 3*time.Second)
		var bobEchoMsg realtime.Message
		if err := json.Unmarshal(bobEchoEnv.Payload, &bobEchoMsg); err != nil {
			t.Fatalf("unmarshal bob echo message: %v", err)
		}
		if bobEchoMsg.SenderID != bobID || bobEchoMsg.Content != bobMsgContent {
			t.Fatalf("unexpected echo received by Bob: %+v", bobEchoMsg)
		}

		// Verify chat history via REST endpoint
		history := getChatHistory(t, env, aliceToken, chatID)
		if len(history) < 2 {
			t.Fatalf("expected at least 2 messages in chat history, got %d: %+v", len(history), history)
		}
		if history[0]["content"] != aliceMsgContent || history[1]["content"] != bobMsgContent {
			t.Fatalf("unexpected chat history order or contents: %+v", history)
		}
		t.Logf("Chat history verified successfully with %d messages", len(history))
	})
}

// TestIntegrationFlow_GroupPostAndComments tests creating group posts and comments.
func TestIntegrationFlow_GroupPostAndComments(t *testing.T) {
	env := setupTestEnv(t)
	ts := time.Now().UnixNano()

	aliceEmail := fmt.Sprintf("alice_gp_%d@example.com", ts)
	bobEmail := fmt.Sprintf("bob_gp_%d@example.com", ts)

	aliceID := registerUserFull(t, env, aliceEmail, "Password123!", "Alice", "Smith", fmt.Sprintf("agp_%d", ts%10000), "1994-01-01", "female", "Dev", testPNG, "a.png")
	bobID := registerUserFull(t, env, bobEmail, "Password123!", "Bob", "Smith", fmt.Sprintf("bgp_%d", (ts+1)%10000), "1994-01-01", "male", "Dev", testPNG, "b.png")

	aliceToken := loginFlowUser(t, env, aliceEmail, "Password123!")
	bobToken := loginFlowUser(t, env, bobEmail, "Password123!")

	// Follow each other so they are connected
	followUser(t, env, bobToken, aliceID)
	acceptFollowRequest(t, env, aliceToken, bobID)

	groupID := createGroup(t, env, aliceToken, "Architecture Study Group", "Deep dive into clean architecture")
	inviteGroupMember(t, env, aliceToken, groupID, bobID)
	respondGroupInvitation(t, env, bobToken, groupID, true)

	// Alice creates a group post
	postID := createGroupPostFull(t, env, aliceToken, groupID, "Vertical Slices in Go", "How to isolate bounded contexts", testPNG, "arch.png")
	if postID == "" {
		t.Fatal("expected non-empty group post ID")
	}

	// Bob comments on the group post
	commentID := createGroupPostCommentFull(t, env, bobToken, postID, "Great breakdown of domain boundaries!", testPNG, "comment.png")
	if commentID == "" {
		t.Fatal("expected non-empty group post comment ID")
	}

	// Bob votes on group post
	voteGroupPost(t, env, bobToken, postID, 1)

	// Verify group feed
	feed := getGroupFeed(t, env, bobToken, groupID)
	if len(feed) == 0 {
		t.Fatal("expected at least 1 post in group feed")
	}
	if feed[0]["title"] != "Vertical Slices in Go" {
		t.Fatalf("unexpected group post title: %+v", feed[0]["title"])
	}
}

// TestIntegrationFlow_ChatGateNonConnected verifies that unconnected users cannot chat.
func TestIntegrationFlow_ChatGateNonConnected(t *testing.T) {
	env := setupTestEnv(t)
	ts := time.Now().UnixNano()

	user1Email := fmt.Sprintf("u1_%d@example.com", ts)
	user2Email := fmt.Sprintf("u2_%d@example.com", ts)

	u1ID := registerUserFull(t, env, user1Email, "Password123!", "User", "One", fmt.Sprintf("u1_%d", ts%10000), "1990-01-01", "prefer_not_to_say", "Test", nil, "")
	registerUserFull(t, env, user2Email, "Password123!", "User", "Two", fmt.Sprintf("u2_%d", (ts+1)%10000), "1990-01-01", "prefer_not_to_say", "Test", nil, "")

	u1Token := loginFlowUser(t, env, user1Email, "Password123!")
	u2Token := loginFlowUser(t, env, user2Email, "Password123!")

	// Set user 1 to private
	togglePrivacy(t, env, u1Token, true)

	// User 2 tries to start chat with User 1 without following
	payload := map[string]string{"userId": u1ID}
	bodyBytes, _ := json.Marshal(payload)
	req, _ := http.NewRequest(http.MethodPost, env.api+"/chat/start", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: u2Token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("chat start request error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 403 Forbidden for non-connected chat start, got %d: %s", resp.StatusCode, string(body))
	}
}

// --- Helper Functions ---

func registerUserFull(t *testing.T, env *testEnv, email, password, firstName, lastName, nickname, dob, gender, aboutMe string, avatarData []byte, avatarFilename string) string {
	t.Helper()

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fields := map[string]string{
		"email":       email,
		"password":    password,
		"firstName":   firstName,
		"lastName":    lastName,
		"nickname":    nickname,
		"dateOfBirth": dob,
		"gender":      gender,
		"aboutMe":     aboutMe,
	}
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			t.Fatalf("write field %s: %v", k, err)
		}
	}

	if len(avatarData) > 0 && avatarFilename != "" {
		part, err := w.CreateFormFile("avatar", avatarFilename)
		if err != nil {
			t.Fatalf("create avatar form file: %v", err)
		}
		if _, err := part.Write(avatarData); err != nil {
			t.Fatalf("write avatar data: %v", err)
		}
	}

	if err := w.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	resp, err := env.client.Post(env.api+"/register", w.FormDataContentType(), &buf)
	if err != nil {
		t.Fatalf("register %s: %v", email, err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("register %s: status=%d body=%s", email, resp.StatusCode, string(respBody))
	}

	var result struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		t.Fatalf("register %s unmarshal: %v body=%s", email, err, string(respBody))
	}
	return result.Data.ID
}

func loginFlowUser(t *testing.T, env *testEnv, identifier, password string) string {
	t.Helper()

	payload := map[string]string{
		"identifier": identifier,
		"password":   password,
	}
	body, _ := json.Marshal(payload)

	resp, err := env.client.Post(env.api+"/login/email", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("login %s: %v", identifier, err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login %s: status=%d body=%s", identifier, resp.StatusCode, string(respBody))
	}

	var result struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		t.Fatalf("login %s unmarshal: %v body=%s", identifier, err, string(respBody))
	}
	if result.Data.Token == "" {
		for _, c := range resp.Cookies() {
			if c.Name == "access_token" {
				return c.Value
			}
		}
		t.Fatalf("login %s: empty token in response", identifier)
	}
	return result.Data.Token
}

func getMe(t *testing.T, env *testEnv, token string) map[string]any {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, env.api+"/me", nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("get me error: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get me: status=%d body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("get me unmarshal: %v body=%s", err, string(body))
	}
	return result.Data
}

func togglePrivacy(t *testing.T, env *testEnv, token string, isPrivate bool) {
	t.Helper()

	bodyBytes, _ := json.Marshal(map[string]bool{"isPrivate": isPrivate})
	req, _ := http.NewRequest(http.MethodPost, env.api+"/user/privacy", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("toggle privacy error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("toggle privacy status=%d body=%s", resp.StatusCode, string(body))
	}
}

func followUser(t *testing.T, env *testEnv, token, targetID string) string {
	t.Helper()

	bodyBytes, _ := json.Marshal(map[string]string{"targetId": targetID})
	req, _ := http.NewRequest(http.MethodPost, env.api+"/follow", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("follow user error: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("follow user status=%d body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("follow user unmarshal: %v body=%s", err, string(body))
	}
	return result.Data.Status
}

func getPendingFollowRequests(t *testing.T, env *testEnv, token string) []map[string]any {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, env.api+"/follow/requests", nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("get pending requests error: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get pending requests status=%d body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("get pending requests unmarshal: %v body=%s", err, string(body))
	}
	return result.Data
}

func acceptFollowRequest(t *testing.T, env *testEnv, token, followerID string) {
	t.Helper()

	bodyBytes, _ := json.Marshal(map[string]string{"followerId": followerID})
	req, _ := http.NewRequest(http.MethodPost, env.api+"/follow/accept", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("accept follow request error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("accept follow request status=%d body=%s", resp.StatusCode, string(body))
	}
}

func getFollowers(t *testing.T, env *testEnv, token, userID string) []map[string]any {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, env.api+"/follow/followers?userId="+userID, nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("get followers error: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get followers status=%d body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("get followers unmarshal: %v body=%s", err, string(body))
	}
	return result.Data
}

func getFollowing(t *testing.T, env *testEnv, token, userID string) []map[string]any {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, env.api+"/follow/following?userId="+userID, nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("get following error: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get following status=%d body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("get following unmarshal: %v body=%s", err, string(body))
	}
	return result.Data
}

func checkAreConnected(t *testing.T, env *testEnv, token, targetID string) bool {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, env.api+"/follow/connected?targetId="+targetID, nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("are connected error: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("are connected status=%d body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			Connected bool `json:"connected"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("are connected unmarshal: %v body=%s", err, string(body))
	}
	return result.Data.Connected
}

func createTopicFull(t *testing.T, env *testEnv, token, title, content, privacy string, imageBytes []byte, imageFilename string) int {
	t.Helper()

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("title", title)
	_ = w.WriteField("content", content)
	_ = w.WriteField("privacy", privacy)

	if len(imageBytes) > 0 && imageFilename != "" {
		part, err := w.CreateFormFile("image", imageFilename)
		if err != nil {
			t.Fatalf("create topic image form file: %v", err)
		}
		_, _ = part.Write(imageBytes)
	}

	if err := w.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req, _ := http.NewRequest(http.MethodPost, env.api+"/topics/create", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("create topic error: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("create topic status=%d body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("create topic unmarshal: %v body=%s", err, string(body))
	}
	id, err := strconv.Atoi(result.Data.ID)
	if err != nil {
		t.Fatalf("parse topic id %q: %v", result.Data.ID, err)
	}
	return id
}

func getFeed(t *testing.T, env *testEnv, token string) []map[string]any {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, env.api+"/topics/feed", nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("get feed error: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get feed status=%d body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			Data []map[string]any `json:"data"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("get feed unmarshal: %v body=%s", err, string(body))
	}
	return result.Data.Data
}

func getTopic(t *testing.T, env *testEnv, token string, topicID int) map[string]any {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/topics/get?id=%d", env.api, topicID), nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("get topic error: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get topic status=%d body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("get topic unmarshal: %v body=%s", err, string(body))
	}
	return result.Data
}

func voteTopic(t *testing.T, env *testEnv, token string, topicID int, reactionType int) {
	t.Helper()

	bodyBytes, _ := json.Marshal(map[string]int{"reactionType": reactionType})
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/topics/vote?id=%d", env.api, topicID), bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("vote topic error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("vote topic status=%d body=%s", resp.StatusCode, string(body))
	}
}

func createCommentFull(t *testing.T, env *testEnv, token string, topicID int, content string, imageBytes []byte, imageFilename string) string {
	t.Helper()

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("topicId", strconv.Itoa(topicID))
	_ = w.WriteField("content", content)

	if len(imageBytes) > 0 && imageFilename != "" {
		part, err := w.CreateFormFile("image", imageFilename)
		if err != nil {
			t.Fatalf("create comment image form file: %v", err)
		}
		_, _ = part.Write(imageBytes)
	}

	if err := w.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req, _ := http.NewRequest(http.MethodPost, env.api+"/comments/create", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("create comment error: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("create comment status=%d body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("create comment unmarshal: %v body=%s", err, string(body))
	}
	return result.Data.ID
}

func getCommentsByTopic(t *testing.T, env *testEnv, token string, topicID int) []map[string]any {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/comments/topic?topicId=%d", env.api, topicID), nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("get comments error: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get comments status=%d body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("get comments unmarshal: %v body=%s", err, string(body))
	}
	return result.Data
}

func createGroup(t *testing.T, env *testEnv, token, title, description string) string {
	t.Helper()

	bodyBytes, _ := json.Marshal(map[string]string{
		"title":       title,
		"description": description,
	})
	req, _ := http.NewRequest(http.MethodPost, env.api+"/groups", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("create group error: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("create group status=%d body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("create group unmarshal: %v body=%s", err, string(body))
	}
	return result.Data.ID
}

func inviteGroupMember(t *testing.T, env *testEnv, token, groupID, userID string) string {
	t.Helper()

	bodyBytes, _ := json.Marshal(map[string]string{"userId": userID})
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/groups/%s/invite", env.api, groupID), bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("invite group member error: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("invite group member status=%d body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("invite group member unmarshal: %v body=%s", err, string(body))
	}
	return result.Data.ID
}

func getPendingGroupInvitations(t *testing.T, env *testEnv, token string) []map[string]any {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, env.api+"/groups/invitations/pending", nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("get pending group invitations error: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get pending group invitations status=%d body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("get pending group invitations unmarshal: %v body=%s", err, string(body))
	}
	return result.Data
}

func respondGroupInvitation(t *testing.T, env *testEnv, token, groupID string, accept bool) {
	t.Helper()

	action := "decline"
	if accept {
		action = "accept"
	}
	bodyBytes, _ := json.Marshal(map[string]string{"action": action})
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/groups/%s/invite/respond", env.api, groupID), bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("respond group invitation error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("respond group invitation status=%d body=%s", resp.StatusCode, string(body))
	}
}

func getGroupMembers(t *testing.T, env *testEnv, token, groupID string) []map[string]any {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/groups/%s/members", env.api, groupID), nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("get group members error: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get group members status=%d body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			Data []map[string]any `json:"data"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("get group members unmarshal: %v body=%s", err, string(body))
	}
	return result.Data.Data
}

func createEvent(t *testing.T, env *testEnv, token, groupID, title, description, eventDate string, options []string) (string, []map[string]any) {
	t.Helper()

	bodyBytes, _ := json.Marshal(map[string]any{
		"title":       title,
		"description": description,
		"eventDate":   eventDate,
		"options":     options,
	})
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/groups/%s/events", env.api, groupID), bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("create event error: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("create event status=%d body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			ID      string           `json:"id"`
			Options []map[string]any `json:"options"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("create event unmarshal: %v body=%s", err, string(body))
	}
	return result.Data.ID, result.Data.Options
}

func respondToEvent(t *testing.T, env *testEnv, token, eventID, optionID string) {
	t.Helper()

	bodyBytes, _ := json.Marshal(map[string]string{"response": optionID})
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/events/%s/respond", env.api, eventID), bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("respond event error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("respond event status=%d body=%s", resp.StatusCode, string(body))
	}
}

func listEventRSVPs(t *testing.T, env *testEnv, token, eventID string) []map[string]any {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/events/%s/rsvps", env.api, eventID), nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("list event rsvps error: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list event rsvps status=%d body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			Options []map[string]any `json:"options"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("list event rsvps unmarshal: %v body=%s", err, string(body))
	}
	return result.Data.Options
}

func startChat(t *testing.T, env *testEnv, token, targetUserID string) string {
	t.Helper()

	bodyBytes, _ := json.Marshal(map[string]string{"userId": targetUserID})
	req, _ := http.NewRequest(http.MethodPost, env.api+"/chat/start", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("start chat error: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("start chat status=%d body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("start chat unmarshal: %v body=%s", err, string(body))
	}
	return result.Data.ID
}

func connectWS(t *testing.T, env *testEnv, token string) *websocket.Conn {
	t.Helper()

	header := http.Header{}
	header.Add("Cookie", "access_token="+token)

	conn, resp, err := websocket.DefaultDialer.Dial(env.wsURL, header)
	if err != nil {
		if resp != nil {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("ws dial failed status=%d: %v (body: %s)", resp.StatusCode, err, string(body))
		}
		t.Fatalf("ws dial failed: %v", err)
	}
	return conn
}

func sendWSEnvelope(t *testing.T, conn *websocket.Conn, env realtime.Envelope) {
	t.Helper()

	data, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("ws marshal envelope: %v", err)
	}
	if err := conn.WriteMessage(websocket.TextMessage, data); err != nil {
		t.Fatalf("ws write message: %v", err)
	}
}

func readWSMessageOfType(t *testing.T, conn *websocket.Conn, expectedType string, timeout time.Duration) realtime.Envelope {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for {
		_ = conn.SetReadDeadline(deadline)
		_, raw, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("ws read message timeout or error waiting for %s: %v", expectedType, err)
		}

		var env realtime.Envelope
		if err := json.Unmarshal(raw, &env); err != nil {
			t.Fatalf("ws unmarshal envelope: %v (raw: %s)", err, string(raw))
		}

		if env.Type == expectedType {
			return env
		}
		if env.Type == realtime.TypeError {
			t.Fatalf("ws received unexpected error envelope waiting for %s: %s", expectedType, string(env.Payload))
		}
		// Skip background notifications/broadcasts like isOnlineStatus.update or ping
	}
}

func getChatHistory(t *testing.T, env *testEnv, token, chatID string) []map[string]any {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/chat/history?chatId=%s", env.api, chatID), nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("get chat history error: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get chat history status=%d body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("get chat history unmarshal: %v body=%s", err, string(body))
	}
	return result.Data
}

func createGroupPostFull(t *testing.T, env *testEnv, token, groupID, title, content string, imageBytes []byte, imageFilename string) string {
	t.Helper()

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("title", title)
	_ = w.WriteField("content", content)

	if len(imageBytes) > 0 && imageFilename != "" {
		part, err := w.CreateFormFile("image", imageFilename)
		if err != nil {
			t.Fatalf("create group post image form file: %v", err)
		}
		_, _ = part.Write(imageBytes)
	}

	if err := w.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/groups/%s/posts", env.api, groupID), &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("create group post error: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("create group post status=%d body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("create group post unmarshal: %v body=%s", err, string(body))
	}
	return result.Data.ID
}

func createGroupPostCommentFull(t *testing.T, env *testEnv, token, postID, content string, imageBytes []byte, imageFilename string) string {
	t.Helper()

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("content", content)

	if len(imageBytes) > 0 && imageFilename != "" {
		part, err := w.CreateFormFile("image", imageFilename)
		if err != nil {
			t.Fatalf("create group post comment image form file: %v", err)
		}
		_, _ = part.Write(imageBytes)
	}

	if err := w.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/groups/posts/%s/comments", env.api, postID), &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("create group post comment error: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("create group post comment status=%d body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("create group post comment unmarshal: %v body=%s", err, string(body))
	}
	return result.Data.ID
}

func voteGroupPost(t *testing.T, env *testEnv, token, postID string, reactionType int) {
	t.Helper()

	bodyBytes, _ := json.Marshal(map[string]int{"reactionType": reactionType})
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/groups/posts/%s/vote", env.api, postID), bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("vote group post error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("vote group post status=%d body=%s", resp.StatusCode, string(body))
	}
}

func getGroupFeed(t *testing.T, env *testEnv, token, groupID string) []map[string]any {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/groups/%s/posts", env.api, groupID), nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("get group feed error: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get group feed status=%d body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			Data []map[string]any `json:"data"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("get group feed unmarshal: %v body=%s", err, string(body))
	}
	return result.Data.Data
}
