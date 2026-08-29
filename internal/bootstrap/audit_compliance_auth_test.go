package bootstrap

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

// TestAuditCompliance_Auth tests all audit checklist criteria for:
// - User Registration with complete fields (Email, Password, First/Last Name, DOB, Gender, About Me, Avatar image).
// - Rejection of duplicate email and duplicate nickname.
// - Rejection of wrong password or unknown user login.
// - Multi-browser session isolation (Guest, User A, User B maintain independent non-interfering state).
func TestAuditCompliance_Auth(t *testing.T) {
	t.Parallel()

	env := setupAuditEnv(t)
	ts := time.Now().UnixNano()

	aliceEmail := fmt.Sprintf("alice_%d@audit.test", ts)
	aliceNick := fmt.Sprintf("alice_%d", ts%100000)
	bobEmail := fmt.Sprintf("bob_%d@audit.test", ts)
	bobNick := fmt.Sprintf("bob_%d", (ts+1)%100000)
	charlieEmail := fmt.Sprintf("charlie_%d@audit.test", ts)
	charlieNick := fmt.Sprintf("charlie_%d", (ts+2)%100000)
	daveEmail := fmt.Sprintf("dave_%d@audit.test", ts)
	daveNick := fmt.Sprintf("dave_%d", (ts+3)%100000)

	var (
		aliceID    string
		bobID      string
		charlieID  string
		daveID     string
		aliceToken string
		bobToken   string
	)

	t.Run("1_RegisterUsersWithFullFields", func(t *testing.T) {
		var err error
		var code int

		// Register Alice with all required & optional fields including avatar PNG
		aliceID, code, err = env.registerUser(t, aliceEmail, "Password123!", "Alice", "Smith", aliceNick, "1995-04-12", "female", "Distributed systems engineer", testAuditPNG, "alice_avatar.png")
		if err != nil || code != http.StatusCreated || aliceID == "" {
			t.Fatalf("register Alice: code=%d err=%v id=%s", code, err, aliceID)
		}

		// Register Bob with avatar JPEG
		bobID, code, err = env.registerUser(t, bobEmail, "Password456!", "Bob", "Builder", bobNick, "1992-08-20", "male", "Frontend enthusiast", testAuditJPEG, "bob_avatar.jpg")
		if err != nil || code != http.StatusCreated || bobID == "" {
			t.Fatalf("register Bob: code=%d err=%v id=%s", code, err, bobID)
		}

		// Register Charlie with avatar GIF
		charlieID, code, err = env.registerUser(t, charlieEmail, "Password789!", "Charlie", "Chaplin", charlieNick, "1990-01-01", "male", "Actor & Comedian", testAuditGIF, "charlie_avatar.gif")
		if err != nil || code != http.StatusCreated || charlieID == "" {
			t.Fatalf("register Charlie: code=%d err=%v id=%s", code, err, charlieID)
		}

		// Register Dave without avatar
		daveID, code, err = env.registerUser(t, daveEmail, "Password000!", "Dave", "Developer", daveNick, "1988-11-05", "other", "Fullstack dev", nil, "")
		if err != nil || code != http.StatusCreated || daveID == "" {
			t.Fatalf("register Dave: code=%d err=%v id=%s", code, err, daveID)
		}
	})

	t.Run("2_DuplicateRegistrationRejections", func(t *testing.T) {
		// Duplicate email registration must be rejected
		_, code, err := env.registerUser(t, aliceEmail, "Password999!", "Alice2", "Smith2", fmt.Sprintf("unique_%d", ts%10000), "1995-04-12", "female", "Duplicate email", nil, "")
		if err == nil && code == http.StatusCreated {
			t.Fatalf("expected duplicate email registration to be rejected, got code=%d", code)
		}

		// Duplicate nickname registration must be rejected
		_, code, err = env.registerUser(t, fmt.Sprintf("unique_%d@audit.test", ts), "Password999!", "Alice3", "Smith3", aliceNick, "1995-04-12", "female", "Duplicate nickname", nil, "")
		if err == nil && code == http.StatusCreated {
			t.Fatalf("expected duplicate nickname registration to be rejected, got code=%d", code)
		}
	})

	t.Run("3_InvalidLoginRejections", func(t *testing.T) {
		// Wrong password
		_, code, err := env.login(t, aliceEmail, "WrongPassword!")
		if err == nil && code == http.StatusOK {
			t.Fatalf("expected wrong password login to fail, got code=%d", code)
		}

		// Non-existent email
		_, code, err = env.login(t, "nonexistent@audit.test", "Password123!")
		if err == nil && code == http.StatusOK {
			t.Fatalf("expected non-existent user login to fail, got code=%d", code)
		}
	})

	t.Run("4_SuccessfulLoginAndSessions", func(t *testing.T) {
		var err error
		var code int

		aliceToken, code, err = env.login(t, aliceEmail, "Password123!")
		if err != nil || code != http.StatusOK || aliceToken == "" {
			t.Fatalf("login Alice failed: code=%d err=%v token=%s", code, err, aliceToken)
		}

		bobToken, code, err = env.login(t, bobEmail, "Password456!")
		if err != nil || code != http.StatusOK || bobToken == "" {
			t.Fatalf("login Bob failed: code=%d err=%v token=%s", code, err, bobToken)
		}
	})

	t.Run("5_MultiBrowserSessionIsolation", func(t *testing.T) {
		// Browser 1 (Guest - no session cookies)
		_, code, err := env.getMe(t, "")
		if err == nil && code == http.StatusOK {
			t.Fatalf("expected guest /me to return 401 Unauthorized, got code=%d", code)
		}

		// Browser 2 (Alice logged in)
		aliceProfile, code, err := env.getMe(t, aliceToken)
		if err != nil || code != http.StatusOK {
			t.Fatalf("Alice /me failed: code=%d err=%v", code, err)
		}
		if aliceProfile["email"] != aliceEmail || aliceProfile["firstName"] != "Alice" || aliceProfile["aboutMe"] != "Distributed systems engineer" {
			t.Fatalf("unexpected Alice profile: %+v", aliceProfile)
		}
		if avatar, ok := aliceProfile["avatarUrl"].(string); !ok || avatar == "" {
			t.Fatalf("expected Alice avatarUrl to be set, got: %+v", aliceProfile["avatarUrl"])
		}

		// Browser 3 (Bob logged in)
		bobProfile, code, err := env.getMe(t, bobToken)
		if err != nil || code != http.StatusOK {
			t.Fatalf("Bob /me failed: code=%d err=%v", code, err)
		}
		if bobProfile["email"] != bobEmail || bobProfile["firstName"] != "Bob" || bobProfile["aboutMe"] != "Frontend enthusiast" {
			t.Fatalf("unexpected Bob profile: %+v", bobProfile)
		}
		if avatar, ok := bobProfile["avatarUrl"].(string); !ok || avatar == "" {
			t.Fatalf("expected Bob avatarUrl to be set, got: %+v", bobProfile["avatarUrl"])
		}

		// Refresh Browser 2 (Alice) to ensure Bob's login didn't overwrite Alice's session
		aliceProfile2, code, err := env.getMe(t, aliceToken)
		if err != nil || code != http.StatusOK {
			t.Fatalf("re-check Alice /me failed: code=%d err=%v", code, err)
		}
		if aliceProfile2["email"] != aliceEmail || aliceProfile2["firstName"] != "Alice" {
			t.Fatalf("Alice session corrupted after Bob login: %+v", aliceProfile2)
		}
	})
}
