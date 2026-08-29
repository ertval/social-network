package bootstrap

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"social-network/internal/core/realtime"
)

// TestAuditCompliance_Chat tests all audit checklist criteria for:
// - Chat relationship gate (cannot chat without a follow connection).
// - Real-time WebSocket 1:1 private messaging.
// - Full UTF-8 emoji support in chat payloads.
// - Real-time group chat broadcast to all group members.
// - WebSocket resilience against malformed envelopes and bad payloads.
func TestAuditCompliance_Chat(t *testing.T) {
	t.Parallel()

	env := setupAuditEnv(t)
	ts := time.Now().UnixNano()

	aliceEmail := fmt.Sprintf("alice_chat_%d@audit.test", ts)
	bobEmail := fmt.Sprintf("bob_chat_%d@audit.test", ts)
	charlieEmail := fmt.Sprintf("charlie_chat_%d@audit.test", ts)
	daveEmail := fmt.Sprintf("dave_chat_%d@audit.test", ts)

	aliceID, _, _ := env.registerUser(t, aliceEmail, "Password123!", "Alice", "Chat", fmt.Sprintf("acht_%d", ts%10000), "1991-01-01", "female", "Alice chat", testAuditPNG, "a.png")
	bobID, _, _ := env.registerUser(t, bobEmail, "Password123!", "Bob", "Chat", fmt.Sprintf("bcht_%d", (ts+1)%10000), "1992-02-02", "male", "Bob chat", testAuditJPEG, "b.jpg")
	_, _, _ = env.registerUser(t, charlieEmail, "Password123!", "Charlie", "Chat", fmt.Sprintf("ccht_%d", (ts+2)%10000), "1993-03-03", "male", "Charlie chat", testAuditGIF, "c.gif")
	daveID, _, _ := env.registerUser(t, daveEmail, "Password123!", "Dave", "Chat", fmt.Sprintf("dcht_%d", (ts+3)%10000), "1994-04-04", "male", "Dave chat", nil, "")

	aliceToken, _, _ := env.login(t, aliceEmail, "Password123!")
	bobToken, _, _ := env.login(t, bobEmail, "Password123!")
	charlieToken, _, _ := env.login(t, charlieEmail, "Password123!")
	daveToken, _, _ := env.login(t, daveEmail, "Password123!")

	var chatID string
	var groupID string

	t.Run("1_ChatRelationshipGate", func(t *testing.T) {
		// Alice tries to start chat with unconnected Dave -> Should fail with 400/403
		_, code, err := env.startChat(t, aliceToken, daveID)
		if err == nil && code == http.StatusOK {
			t.Fatalf("expected chat start with unconnected user to fail, got code=%d", code)
		}

		// Alice follows Dave
		env.followUser(t, aliceToken, daveID)

		// Now Alice starts chat with Dave -> Succeeds with 200 OK
		var startErr error
		chatID, code, startErr = env.startChat(t, aliceToken, daveID)
		if startErr != nil || code != http.StatusOK || chatID == "" {
			t.Fatalf("start chat after follow failed: code=%d err=%v chatID=%s", code, startErr, chatID)
		}
	})

	t.Run("2_RealTimePrivateChatAndEmojis", func(t *testing.T) {
		// Alice and Dave connect to WebSocket
		aliceWS := env.connectWS(t, aliceToken)
		defer aliceWS.Close()

		daveWS := env.connectWS(t, daveToken)
		defer daveWS.Close()

		// Alice opens chat
		openPayload, _ := json.Marshal(realtime.ChatOpenClosePayload{ChatID: chatID})
		sendAuditWSEnvelope(t, aliceWS, realtime.Envelope{
			Type:    realtime.TypeChatOpen,
			Payload: openPayload,
		})

		// Dave opens chat
		sendAuditWSEnvelope(t, daveWS, realtime.Envelope{
			Type:    realtime.TypeChatOpen,
			Payload: openPayload,
		})

		// Alice sends message with UTF-8 emojis
		emojiMsg := "Hello Dave! 👋🚀✨ Testing real-time chat with emojis! 🥳🔥"
		sendPayload, _ := json.Marshal(realtime.SendPayload{
			ChatID:          chatID,
			Content:         emojiMsg,
			ClientMessageID: "msg-alice-1",
		})
		sendAuditWSEnvelope(t, aliceWS, realtime.Envelope{
			Type:      realtime.TypeChatSend,
			RequestID: "req-1",
			Payload:   sendPayload,
		})

		// Dave receives message
		daveReceived := readAuditWSMessageOfType(t, daveWS, realtime.TypeChatMessage, 3*time.Second)
		var msgPayload realtime.Message
		if err := json.Unmarshal(daveReceived.Payload, &msgPayload); err != nil {
			t.Fatalf("unmarshal received message payload: %v", err)
		}
		if msgPayload.SenderID != aliceID || msgPayload.Content != emojiMsg {
			t.Fatalf("unexpected message received by Dave: %+v", msgPayload)
		}

		// Alice also receives echo/ack of her own message
		_ = readAuditWSMessageOfType(t, aliceWS, realtime.TypeChatMessage, 3*time.Second)

		// Dave replies with emojis
		replyMsg := "Got it loud and clear Alice! 🎉👍"
		replyPayload, _ := json.Marshal(realtime.SendPayload{
			ChatID:          chatID,
			Content:         replyMsg,
			ClientMessageID: "msg-dave-1",
		})
		sendAuditWSEnvelope(t, daveWS, realtime.Envelope{
			Type:      realtime.TypeChatSend,
			RequestID: "req-2",
			Payload:   replyPayload,
		})

		// Alice receives reply
		aliceReceived := readAuditWSMessageOfType(t, aliceWS, realtime.TypeChatMessage, 3*time.Second)
		var replyRecv realtime.Message
		if err := json.Unmarshal(aliceReceived.Payload, &replyRecv); err != nil {
			t.Fatalf("unmarshal received reply payload: %v", err)
		}
		if replyRecv.SenderID != daveID || replyRecv.Content != replyMsg {
			t.Fatalf("unexpected reply received by Alice: %+v", replyRecv)
		}
	})

	t.Run("3_RealTimeGroupChat", func(t *testing.T) {
		// 1. Setup group with Alice (creator), Bob, Charlie
		env.followUser(t, bobToken, aliceID)
		var err error
		groupID, _, err = env.createGroup(t, aliceToken, "Realtime Architecture Chat Group", "Sync room")
		if err != nil {
			t.Fatalf("create group: %v", err)
		}
		env.inviteGroupMember(t, aliceToken, groupID, bobID)
		env.respondGroupInvite(t, bobToken, groupID, "accept")

		reqID, _, _ := env.requestGroupJoin(t, charlieToken, groupID)
		env.respondGroupJoin(t, aliceToken, reqID, "accept")

		// 2. Connect Alice, Bob, Charlie to WS
		aliceWS := env.connectWS(t, aliceToken)
		defer aliceWS.Close()

		bobWS := env.connectWS(t, bobToken)
		defer bobWS.Close()

		charlieWS := env.connectWS(t, charlieToken)
		defer charlieWS.Close()

		// Bob broadcasts message to group
		groupMsg := "Team sync starting now 🗓️🎙️"
		groupPayload, _ := json.Marshal(realtime.GroupChatSendPayload{
			GroupID: groupID,
			Content: groupMsg,
		})
		sendAuditWSEnvelope(t, bobWS, realtime.Envelope{
			Type:      realtime.TypeGroupChatSend,
			RequestID: "grp-msg-1",
			Payload:   groupPayload,
		})

		// Alice receives broadcast
		aliceReceived := readAuditWSMessageOfType(t, aliceWS, realtime.TypeGroupChatMessage, 3*time.Second)
		var aliceGrpMsg realtime.GroupChatMessagePayload
		if err := json.Unmarshal(aliceReceived.Payload, &aliceGrpMsg); err != nil {
			t.Fatalf("unmarshal alice group msg: %v", err)
		}
		if aliceGrpMsg.SenderID != bobID || aliceGrpMsg.Content != groupMsg {
			t.Fatalf("unexpected group msg for Alice: %+v", aliceGrpMsg)
		}

		// Charlie receives broadcast
		charlieReceived := readAuditWSMessageOfType(t, charlieWS, realtime.TypeGroupChatMessage, 3*time.Second)
		var charlieGrpMsg realtime.GroupChatMessagePayload
		if err := json.Unmarshal(charlieReceived.Payload, &charlieGrpMsg); err != nil {
			t.Fatalf("unmarshal charlie group msg: %v", err)
		}
		if charlieGrpMsg.SenderID != bobID || charlieGrpMsg.Content != groupMsg {
			t.Fatalf("unexpected group msg for Charlie: %+v", charlieGrpMsg)
		}
	})

	t.Run("4_MalformedEnvelopeResilience", func(t *testing.T) {
		aliceWS := env.connectWS(t, aliceToken)
		defer aliceWS.Close()

		// Send raw malformed payload over WebSocket
		_ = aliceWS.WriteMessage(websocket.TextMessage, []byte(`{"type":"chat.send","payload":{bad_json}}`))

		// Verify client receives error response without server crashing
		errEnv := readAuditWSMessageOfType(t, aliceWS, realtime.TypeError, 2*time.Second)
		if errEnv.Type != realtime.TypeError {
			t.Fatalf("expected error envelope, got: %+v", errEnv)
		}

		// Verify connection remains functional with ping/pong
		sendAuditWSEnvelope(t, aliceWS, realtime.Envelope{
			Type:      realtime.TypePing,
			RequestID: "ping-1",
		})
		pongEnv := readAuditWSMessageOfType(t, aliceWS, realtime.TypePong, 2*time.Second)
		if pongEnv.Type != realtime.TypePong {
			t.Fatalf("expected pong reply after error, got: %+v", pongEnv)
		}
	})
}
