package store

import (
	"context"
	"testing"
	"time"

	"social-network/internal/user"
)

func TestSearchUsers_MatchesColumns(t *testing.T) {
	s := setupStore(t)
	ctx := context.Background()

	seedUser(t, s, &user.User{ID: "u1", Email: "alice@example.com", Nickname: "alice", FirstName: "Alice", LastName: "Smith", PasswordHash: "h", CreatedAt: time.Now()})
	seedUser(t, s, &user.User{ID: "u2", Email: "bob@example.com", Nickname: "bobby", FirstName: "Bob", LastName: "Alice", PasswordHash: "h", CreatedAt: time.Now()})
	seedUser(t, s, &user.User{ID: "u3", Email: "carol@example.com", Nickname: "carol", FirstName: "Carol", LastName: "Jones", PasswordHash: "h", CreatedAt: time.Now()})

	users, err := s.SearchUsers(ctx, "alice", 10, 0)
	if err != nil {
		t.Fatalf("SearchUsers(alice) error = %v", err)
	}
	if len(users) != 2 {
		t.Fatalf("SearchUsers(alice) returned %d users, want 2", len(users))
	}

	users, err = s.SearchUsers(ctx, "carol", 10, 0)
	if err != nil {
		t.Fatalf("SearchUsers(carol) error = %v", err)
	}
	if len(users) != 1 || users[0].ID != "u3" {
		t.Fatalf("SearchUsers(carol) = %+v, want [u3]", users)
	}

	users, err = s.SearchUsers(ctx, "", 10, 0)
	if err != nil {
		t.Fatalf("SearchUsers(empty) error = %v", err)
	}
	if len(users) != 3 {
		t.Fatalf("SearchUsers(empty) returned %d users, want 3", len(users))
	}
	if users[0].Nickname != "alice" {
		t.Errorf("users[0].Nickname = %q, want %q (sorted)", users[0].Nickname, "alice")
	}
}

func TestSearchUsers_Paginates(t *testing.T) {
	s := setupStore(t)
	ctx := context.Background()

	seedUser(t, s, &user.User{ID: "u1", Email: "a@example.com", Nickname: "alice", PasswordHash: "h", CreatedAt: time.Now()})
	seedUser(t, s, &user.User{ID: "u2", Email: "b@example.com", Nickname: "bob", PasswordHash: "h", CreatedAt: time.Now()})
	seedUser(t, s, &user.User{ID: "u3", Email: "c@example.com", Nickname: "carol", PasswordHash: "h", CreatedAt: time.Now()})

	users, err := s.SearchUsers(ctx, "", 2, 2)
	if err != nil {
		t.Fatalf("SearchUsers(page2) error = %v", err)
	}
	if len(users) != 1 {
		t.Fatalf("SearchUsers(page2) returned %d users, want 1", len(users))
	}
	if users[0].Nickname != "carol" {
		t.Errorf("users[0].Nickname = %q, want %q", users[0].Nickname, "carol")
	}
}

func TestCountUsers_MatchesFilter(t *testing.T) {
	s := setupStore(t)
	ctx := context.Background()

	seedUser(t, s, &user.User{ID: "u1", Email: "alice@example.com", Nickname: "alice", FirstName: "Alice", LastName: "Smith", PasswordHash: "h", CreatedAt: time.Now()})
	seedUser(t, s, &user.User{ID: "u2", Email: "bob@example.com", Nickname: "bobby", FirstName: "Bob", LastName: "Alice", PasswordHash: "h", CreatedAt: time.Now()})
	seedUser(t, s, &user.User{ID: "u3", Email: "carol@example.com", Nickname: "carol", FirstName: "Carol", LastName: "Jones", PasswordHash: "h", CreatedAt: time.Now()})

	count, err := s.CountUsers(ctx, "alice")
	if err != nil {
		t.Fatalf("CountUsers(alice) error = %v", err)
	}
	if count != 2 {
		t.Errorf("CountUsers(alice) = %d, want 2", count)
	}

	count, err = s.CountUsers(ctx, "nomatch")
	if err != nil {
		t.Fatalf("CountUsers(nomatch) error = %v", err)
	}
	if count != 0 {
		t.Errorf("CountUsers(nomatch) = %d, want 0", count)
	}

	count, err = s.CountUsers(ctx, "")
	if err != nil {
		t.Fatalf("CountUsers(empty) error = %v", err)
	}
	if count != 3 {
		t.Errorf("CountUsers(empty) = %d, want 3", count)
	}
}

func TestSearchUsersExcluding_ExcludesSelfAndFollowed(t *testing.T) {
	s := setupStore(t)
	ctx := context.Background()

	seedUser(t, s, &user.User{ID: "u1", Email: "alice@example.com", Nickname: "alice", PasswordHash: "h", CreatedAt: time.Now()})
	seedUser(t, s, &user.User{ID: "u2", Email: "bob@example.com", Nickname: "bob", PasswordHash: "h", CreatedAt: time.Now()})
	seedUser(t, s, &user.User{ID: "u3", Email: "carol@example.com", Nickname: "carol", PasswordHash: "h", CreatedAt: time.Now()})
	seedUser(t, s, &user.User{ID: "u4", Email: "dave@example.com", Nickname: "dave", PasswordHash: "h", CreatedAt: time.Now()})

	if _, err := s.db.ExecContext(ctx, `INSERT INTO follows (follower_id, followee_id) VALUES (?, ?)`, "u1", "u2"); err != nil {
		t.Fatalf("seed follow: %v", err)
	}

	users, err := s.SearchUsersExcluding(ctx, "", "u1", 10, 0)
	if err != nil {
		t.Fatalf("SearchUsersExcluding() error = %v", err)
	}
	if len(users) != 2 {
		t.Fatalf("SearchUsersExcluding() returned %d users, want 2", len(users))
	}
	if users[0].Nickname != "carol" || users[1].Nickname != "dave" {
		t.Errorf("SearchUsersExcluding() = %+v, want [carol dave]", users)
	}

	count, err := s.CountUsersExcluding(ctx, "", "u1")
	if err != nil {
		t.Fatalf("CountUsersExcluding() error = %v", err)
	}
	if count != 2 {
		t.Errorf("CountUsersExcluding() = %d, want 2", count)
	}

	searched, err := s.SearchUsersExcluding(ctx, "bob", "u1", 10, 0)
	if err != nil {
		t.Fatalf("SearchUsersExcluding(bob) error = %v", err)
	}
	if len(searched) != 0 {
		t.Errorf("SearchUsersExcluding(bob) = %+v, want empty (followed user)", searched)
	}
}

func TestSearchUsersExcluding_ExcludesPendingFollowRequests(t *testing.T) {
	s := setupStore(t)
	ctx := context.Background()
	seedUser(t, s, &user.User{ID: "u1", Email: "alice@test.com", Nickname: "a", PasswordHash: "h", CreatedAt: time.Now()})
	seedUser(t, s, &user.User{ID: "u2", Email: "bob@test.com", Nickname: "b", PasswordHash: "h", CreatedAt: time.Now()})
	seedUser(t, s, &user.User{ID: "u3", Email: "carol@test.com", Nickname: "c", PasswordHash: "h", CreatedAt: time.Now()})
	if _, err := s.db.ExecContext(ctx, `INSERT INTO follow_requests (follower_id, followee_id) VALUES (?, ?)`, "u1", "u2"); err != nil {
		t.Fatalf("seed follow request: %v", err)
	}
	users, err := s.SearchUsersExcluding(ctx, "", "u1", 10, 0)
	if err != nil {
		t.Fatalf("SearchUsersExcluding() error = %v", err)
	}
	if len(users) != 1 || users[0].Nickname != "c" {
		t.Errorf("SearchUsersExcluding() = %+v, want [c]", users)
	}
	count, err := s.CountUsersExcluding(ctx, "", "u1")
	if err != nil {
		t.Fatalf("CountUsersExcluding() error = %v", err)
	}
	if count != 1 {
		t.Errorf("CountUsersExcluding() = %d, want 1", count)
	}
}

func TestSearchUsersExcluding_EmptyViewerBehavesLikeSearchUsers(t *testing.T) {
	s := setupStore(t)
	ctx := context.Background()

	seedUser(t, s, &user.User{ID: "u1", Email: "alice@example.com", Nickname: "alice", PasswordHash: "h", CreatedAt: time.Now()})
	seedUser(t, s, &user.User{ID: "u2", Email: "bob@example.com", Nickname: "bob", PasswordHash: "h", CreatedAt: time.Now()})

	users, err := s.SearchUsersExcluding(ctx, "", "", 10, 0)
	if err != nil {
		t.Fatalf("SearchUsersExcluding(empty viewer) error = %v", err)
	}
	if len(users) != 2 {
		t.Errorf("SearchUsersExcluding(empty viewer) = %+v, want 2 users", users)
	}

	count, err := s.CountUsersExcluding(ctx, "", "")
	if err != nil {
		t.Fatalf("CountUsersExcluding(empty viewer) error = %v", err)
	}
	if count != 2 {
		t.Errorf("CountUsersExcluding(empty viewer) = %d, want 2", count)
	}
}
