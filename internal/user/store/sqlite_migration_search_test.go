package store

import (
	"context"
	"testing"
	"time"

	"social-network/internal/user"
)

func TestUserMigration_SearchAndCountUsers(t *testing.T) {
	db := setupUserMigrationDB(t)
	defer db.Close()

	s := NewSQLiteStore(db)
	ctx := context.Background()

	users := []*user.User{
		{ID: "u-s1", Email: "alice@company.com", PasswordHash: "h", FirstName: "Alice", LastName: "Smith", Nickname: "asmith", CreatedAt: time.Now().UTC()},
		{ID: "u-s2", Email: "bob@company.com", PasswordHash: "h", FirstName: "Bob", LastName: "Jones", Nickname: "bjones", CreatedAt: time.Now().UTC()},
		{ID: "u-s3", Email: "carol@domain.org", PasswordHash: "h", FirstName: "Carol", LastName: "Smith", Nickname: "csmith", CreatedAt: time.Now().UTC()},
	}
	for _, u := range users {
		if err := s.Create(ctx, u); err != nil {
			t.Fatalf("Create(%s) error = %v", u.ID, err)
		}
	}

	// Search for "Smith"
	results, err := s.SearchUsers(ctx, "Smith", 10, 0)
	if err != nil {
		t.Fatalf("SearchUsers(Smith) error = %v", err)
	}
	if len(results) != 2 {
		t.Errorf("SearchUsers(Smith) len = %d, want 2", len(results))
	}

	count, err := s.CountUsers(ctx, "Smith")
	if err != nil {
		t.Fatalf("CountUsers(Smith) error = %v", err)
	}
	if count != 2 {
		t.Errorf("CountUsers(Smith) = %d, want 2", count)
	}

	// Search with pagination
	page1, err := s.SearchUsers(ctx, "", 2, 0)
	if err != nil {
		t.Fatalf("SearchUsers(page 1) error = %v", err)
	}
	if len(page1) != 2 {
		t.Errorf("SearchUsers(page 1) len = %d, want 2", len(page1))
	}
}

func TestUserMigration_SearchUsersExcluding(t *testing.T) {
	db := setupUserMigrationDB(t)
	defer db.Close()

	s := NewSQLiteStore(db)
	ctx := context.Background()

	u1 := &user.User{ID: "u-me", Email: "me@example.com", PasswordHash: "h", FirstName: "Me", LastName: "Self", Nickname: "myself", CreatedAt: time.Now().UTC()}
	u2 := &user.User{ID: "u-f1", Email: "followed@example.com", PasswordHash: "h", FirstName: "Followed", LastName: "User", Nickname: "followed", CreatedAt: time.Now().UTC()}
	u3 := &user.User{ID: "u-r1", Email: "requested@example.com", PasswordHash: "h", FirstName: "Req", LastName: "User", Nickname: "requested", CreatedAt: time.Now().UTC()}
	u4 := &user.User{ID: "u-other", Email: "other@example.com", PasswordHash: "h", FirstName: "Other", LastName: "User", Nickname: "other", CreatedAt: time.Now().UTC()}

	for _, u := range []*user.User{u1, u2, u3, u4} {
		if err := s.Create(ctx, u); err != nil {
			t.Fatalf("Create(%s) error = %v", u.ID, err)
		}
	}

	// Insert follow and follow_request
	_, err := db.ExecContext(ctx, `INSERT INTO follows (follower_id, followee_id) VALUES (?, ?)`, "u-me", "u-f1")
	if err != nil {
		t.Fatalf("insert follow: %v", err)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO follow_requests (follower_id, followee_id) VALUES (?, ?)`, "u-me", "u-r1")
	if err != nil {
		t.Fatalf("insert follow_request: %v", err)
	}

	// Search excluding for "User" — should match u-other only (u-me, u-f1, u-r1 excluded)
	results, err := s.SearchUsersExcluding(ctx, "User", "u-me", 10, 0)
	if err != nil {
		t.Fatalf("SearchUsersExcluding() error = %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("SearchUsersExcluding() len = %d, want 1", len(results))
	}
	if results[0].ID != "u-other" {
		t.Errorf("SearchUsersExcluding() got %s, want u-other", results[0].ID)
	}

	count, err := s.CountUsersExcluding(ctx, "User", "u-me")
	if err != nil {
		t.Fatalf("CountUsersExcluding() error = %v", err)
	}
	if count != 1 {
		t.Errorf("CountUsersExcluding() = %d, want 1", count)
	}
}
