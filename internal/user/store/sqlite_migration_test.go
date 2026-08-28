package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"social-network/internal/user"

	_ "github.com/mattn/go-sqlite3"
)

func setupUserMigrationDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("failed to open in-memory db: %v", err)
	}

	_, err = db.ExecContext(context.Background(), `
		PRAGMA foreign_keys = ON;

		CREATE TABLE IF NOT EXISTS users (
			id TEXT PRIMARY KEY,
			email TEXT UNIQUE NOT NULL,
			password_hash TEXT NOT NULL,
			first_name TEXT NOT NULL,
			last_name TEXT NOT NULL,
			avatar_url TEXT,
			username TEXT UNIQUE,
			date_of_birth DATE,
			about_me TEXT,
			is_private BOOLEAN NOT NULL DEFAULT 0,
			gender TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP
		);

		CREATE TABLE IF NOT EXISTS follows (
			follower_id TEXT NOT NULL,
			followee_id TEXT NOT NULL,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY(follower_id, followee_id),
			FOREIGN KEY(follower_id) REFERENCES users(id) ON DELETE CASCADE,
			FOREIGN KEY(followee_id) REFERENCES users(id) ON DELETE CASCADE
		);

		CREATE TABLE IF NOT EXISTS follow_requests (
			follower_id TEXT NOT NULL,
			followee_id TEXT NOT NULL,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY(follower_id, followee_id),
			FOREIGN KEY(follower_id) REFERENCES users(id) ON DELETE CASCADE,
			FOREIGN KEY(followee_id) REFERENCES users(id) ON DELETE CASCADE
		);
	`)
	if err != nil {
		t.Fatalf("failed to create user migration schema: %v", err)
	}

	return db
}

func TestUserMigration_CreateAndGetByID(t *testing.T) {
	db := setupUserMigrationDB(t)
	defer db.Close()

	s := NewSQLiteStore(db)
	ctx := context.Background()

	dob := time.Date(1995, 5, 15, 0, 0, 0, 0, time.UTC)
	now := time.Now().UTC().Truncate(time.Second)

	hashed := "$2a$12$" + "hashedpasswordexample"
	u := &user.User{
		ID:           "u-1",
		Email:        "alice@example.com",
		PasswordHash: hashed,
		FirstName:    "Alice",
		LastName:     "Wonderland",
		Nickname:     "alice_w",
		DateOfBirth:  dob,
		AboutMe:      "Curiouser and curiouser!",
		Gender:       "female",
		AvatarPath:   "/uploads/avatars/alice.png",
		IsPrivate:    true,
		CreatedAt:    now,
	}

	if err := s.Create(ctx, u); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	got, err := s.GetByID(ctx, "u-1")
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}

	if got.ID != u.ID {
		t.Errorf("ID = %q, want %q", got.ID, u.ID)
	}
	if got.Email != u.Email {
		t.Errorf("Email = %q, want %q", got.Email, u.Email)
	}
	if got.PasswordHash != u.PasswordHash {
		t.Errorf("PasswordHash = %q, want %q", got.PasswordHash, u.PasswordHash)
	}
	if got.FirstName != u.FirstName {
		t.Errorf("FirstName = %q, want %q", got.FirstName, u.FirstName)
	}
	if got.LastName != u.LastName {
		t.Errorf("LastName = %q, want %q", got.LastName, u.LastName)
	}
	if got.Nickname != u.Nickname {
		t.Errorf("Nickname = %q, want %q", got.Nickname, u.Nickname)
	}
	if !got.DateOfBirth.Equal(dob) {
		t.Errorf("DateOfBirth = %v, want %v", got.DateOfBirth, dob)
	}
	if got.AboutMe != u.AboutMe {
		t.Errorf("AboutMe = %q, want %q", got.AboutMe, u.AboutMe)
	}
	if got.Gender != u.Gender {
		t.Errorf("Gender = %q, want %q", got.Gender, u.Gender)
	}
	if got.AvatarPath != u.AvatarPath {
		t.Errorf("AvatarPath = %q, want %q", got.AvatarPath, u.AvatarPath)
	}
	if got.IsPrivate != u.IsPrivate {
		t.Errorf("IsPrivate = %v, want %v", got.IsPrivate, u.IsPrivate)
	}
}

func TestUserMigration_Create_NullOptionalFields(t *testing.T) {
	db := setupUserMigrationDB(t)
	defer db.Close()

	s := NewSQLiteStore(db)
	ctx := context.Background()

	u := &user.User{
		ID:           "u-null",
		Email:        "bob@example.com",
		PasswordHash: "$2a$12$passwordhash",
		FirstName:    "Bob",
		LastName:     "Builder",
		Nickname:     "bob",
		CreatedAt:    time.Now().UTC(),
	}

	if err := s.Create(ctx, u); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	got, err := s.GetByID(ctx, "u-null")
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}

	if got.AvatarPath != "" {
		t.Errorf("AvatarPath = %q, want empty", got.AvatarPath)
	}
	if !got.DateOfBirth.IsZero() {
		t.Errorf("DateOfBirth = %v, want zero time", got.DateOfBirth)
	}
	if got.AboutMe != "" {
		t.Errorf("AboutMe = %q, want empty", got.AboutMe)
	}
	if got.Gender != "" {
		t.Errorf("Gender = %q, want empty", got.Gender)
	}
	if got.IsPrivate != false {
		t.Errorf("IsPrivate = %v, want false", got.IsPrivate)
	}
}

func TestUserMigration_Create_UniqueConstraints(t *testing.T) {
	db := setupUserMigrationDB(t)
	defer db.Close()

	s := NewSQLiteStore(db)
	ctx := context.Background()

	u1 := &user.User{
		ID:           "u-unique-1",
		Email:        "unique@example.com",
		PasswordHash: "hash1",
		FirstName:    "Unique",
		LastName:     "One",
		Nickname:     "unique_user",
		CreatedAt:    time.Now().UTC(),
	}
	if err := s.Create(ctx, u1); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	// Duplicate email
	dupEmail := &user.User{
		ID:           "u-unique-2",
		Email:        "unique@example.com",
		PasswordHash: "hash2",
		FirstName:    "Unique",
		LastName:     "Two",
		Nickname:     "another_user",
		CreatedAt:    time.Now().UTC(),
	}
	if err := s.Create(ctx, dupEmail); err == nil {
		t.Error("expected error for duplicate email, got nil")
	}

	// Duplicate username
	dupUsername := &user.User{
		ID:           "u-unique-3",
		Email:        "different@example.com",
		PasswordHash: "hash3",
		FirstName:    "Unique",
		LastName:     "Three",
		Nickname:     "unique_user",
		CreatedAt:    time.Now().UTC(),
	}
	if err := s.Create(ctx, dupUsername); err == nil {
		t.Error("expected error for duplicate username, got nil")
	}
}

func TestUserMigration_GetByID_NotFound(t *testing.T) {
	db := setupUserMigrationDB(t)
	defer db.Close()

	s := NewSQLiteStore(db)
	ctx := context.Background()

	_, err := s.GetByID(ctx, "nonexistent-id")
	if err == nil {
		t.Fatal("expected error for nonexistent user, got nil")
	}
	if !errors.Is(err, user.ErrUserNotFound) {
		t.Errorf("error = %v, want %v", err, user.ErrUserNotFound)
	}
}

func TestUserMigration_GetByEmail_FoundAndNotFound(t *testing.T) {
	db := setupUserMigrationDB(t)
	defer db.Close()

	s := NewSQLiteStore(db)
	ctx := context.Background()

	u := &user.User{
		ID:           "u-email-1",
		Email:        "found@example.com",
		PasswordHash: "hash",
		FirstName:    "Found",
		LastName:     "User",
		Nickname:     "found_user",
		CreatedAt:    time.Now().UTC(),
	}
	if err := s.Create(ctx, u); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	got, err := s.GetByEmail(ctx, "found@example.com")
	if err != nil {
		t.Fatalf("GetByEmail() error = %v", err)
	}
	if got.ID != "u-email-1" {
		t.Errorf("ID = %q, want u-email-1", got.ID)
	}

	_, err = s.GetByEmail(ctx, "missing@example.com")
	if err == nil {
		t.Fatal("expected error for missing email, got nil")
	}
	if !errors.Is(err, user.ErrUserNotFound) {
		t.Errorf("error = %v, want %v", err, user.ErrUserNotFound)
	}
}

func TestUserMigration_GetByUsername_FoundAndNotFound(t *testing.T) {
	db := setupUserMigrationDB(t)
	defer db.Close()

	s := NewSQLiteStore(db)
	ctx := context.Background()

	u := &user.User{
		ID:           "u-nick-1",
		Email:        "nick@example.com",
		PasswordHash: "hash",
		FirstName:    "Nick",
		LastName:     "Name",
		Nickname:     "superstar",
		CreatedAt:    time.Now().UTC(),
	}
	if err := s.Create(ctx, u); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	got, err := s.GetByUsername(ctx, "superstar")
	if err != nil {
		t.Fatalf("GetByUsername() error = %v", err)
	}
	if got.ID != "u-nick-1" {
		t.Errorf("ID = %q, want u-nick-1", got.ID)
	}

	_, err = s.GetByUsername(ctx, "ghost")
	if err == nil {
		t.Fatal("expected error for missing username, got nil")
	}
	if !errors.Is(err, user.ErrUserNotFound) {
		t.Errorf("error = %v, want %v", err, user.ErrUserNotFound)
	}
}

func TestUserMigration_Update_SuccessAndNotFound(t *testing.T) {
	db := setupUserMigrationDB(t)
	defer db.Close()

	s := NewSQLiteStore(db)
	ctx := context.Background()

	u := &user.User{
		ID:           "u-upd-1",
		Email:        "before@example.com",
		PasswordHash: "oldhash",
		FirstName:    "Before",
		LastName:     "Update",
		Nickname:     "updater",
		CreatedAt:    time.Now().UTC(),
	}
	if err := s.Create(ctx, u); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	newDob := time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC)
	u.Email = "after@example.com"
	u.PasswordHash = "newhash"
	u.FirstName = "After"
	u.LastName = "Updated"
	u.AvatarPath = "/new/avatar.jpg"
	u.DateOfBirth = newDob
	u.AboutMe = "Updated bio"
	u.Gender = "non-binary"
	u.IsPrivate = true

	if err := s.Update(ctx, u); err != nil {
		t.Fatalf("Update() error = %v", err)
	}

	got, err := s.GetByID(ctx, "u-upd-1")
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	if got.Email != "after@example.com" {
		t.Errorf("Email = %q, want after@example.com", got.Email)
	}
	if got.PasswordHash != "newhash" {
		t.Errorf("PasswordHash = %q, want newhash", got.PasswordHash)
	}
	if got.FirstName != "After" || got.LastName != "Updated" {
		t.Errorf("Name = %q %q, want After Updated", got.FirstName, got.LastName)
	}
	if got.AvatarPath != "/new/avatar.jpg" {
		t.Errorf("AvatarPath = %q, want /new/avatar.jpg", got.AvatarPath)
	}
	if !got.DateOfBirth.Equal(newDob) {
		t.Errorf("DateOfBirth = %v, want %v", got.DateOfBirth, newDob)
	}
	if got.AboutMe != "Updated bio" {
		t.Errorf("AboutMe = %q, want Updated bio", got.AboutMe)
	}
	if got.Gender != "non-binary" {
		t.Errorf("Gender = %q, want non-binary", got.Gender)
	}
	if !got.IsPrivate {
		t.Error("IsPrivate = false, want true")
	}

	// Update nonexistent user
	nonexistent := &user.User{
		ID:    "nonexistent",
		Email: "non@example.com",
	}
	err = s.Update(ctx, nonexistent)
	if err == nil {
		t.Fatal("expected error updating nonexistent user, got nil")
	}
	if !errors.Is(err, user.ErrUserNotFound) {
		t.Errorf("error = %v, want %v", err, user.ErrUserNotFound)
	}
}

func TestUserMigration_TogglePrivacy_And_IsPrivate(t *testing.T) {
	db := setupUserMigrationDB(t)
	defer db.Close()

	s := NewSQLiteStore(db)
	ctx := context.Background()

	u := &user.User{
		ID:           "u-priv-1",
		Email:        "priv@example.com",
		PasswordHash: "hash",
		FirstName:    "Priv",
		LastName:     "User",
		Nickname:     "priv_user",
		IsPrivate:    false,
		CreatedAt:    time.Now().UTC(),
	}
	if err := s.Create(ctx, u); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	isPriv, err := s.IsPrivate(ctx, "u-priv-1")
	if err != nil {
		t.Fatalf("IsPrivate() error = %v", err)
	}
	if isPriv {
		t.Errorf("IsPrivate() = true, want false initially")
	}

	if err := s.TogglePrivacy(ctx, "u-priv-1", true); err != nil { //nolint:govet
		t.Fatalf("TogglePrivacy(true) error = %v", err)
	}

	isPriv, err = s.IsPrivate(ctx, "u-priv-1")
	if err != nil {
		t.Fatalf("IsPrivate() error = %v", err)
	}
	if !isPriv {
		t.Errorf("IsPrivate() = false, want true after toggle")
	}

	// Nonexistent user toggle
	err = s.TogglePrivacy(ctx, "u-missing", true)
	if err == nil || !errors.Is(err, user.ErrUserNotFound) {
		t.Errorf("TogglePrivacy(missing) error = %v, want %v", err, user.ErrUserNotFound)
	}

	// Nonexistent user IsPrivate
	_, err = s.IsPrivate(ctx, "u-missing")
	if err == nil || !errors.Is(err, user.ErrUserNotFound) {
		t.Errorf("IsPrivate(missing) error = %v, want %v", err, user.ErrUserNotFound)
	}
}

func TestUserMigration_ListAll(t *testing.T) {
	db := setupUserMigrationDB(t)
	defer db.Close()

	s := NewSQLiteStore(db)
	ctx := context.Background()

	users := []*user.User{
		{ID: "u-3", Email: "c@example.com", PasswordHash: "h", FirstName: "C", LastName: "C", Nickname: "charlie", CreatedAt: time.Now().UTC()},
		{ID: "u-1", Email: "a@example.com", PasswordHash: "h", FirstName: "A", LastName: "A", Nickname: "alice", CreatedAt: time.Now().UTC()},
		{ID: "u-2", Email: "b@example.com", PasswordHash: "h", FirstName: "B", LastName: "B", Nickname: "bob", CreatedAt: time.Now().UTC()},
	}
	for _, u := range users {
		if err := s.Create(ctx, u); err != nil {
			t.Fatalf("Create(%s) error = %v", u.ID, err)
		}
	}

	list, err := s.ListAll(ctx)
	if err != nil {
		t.Fatalf("ListAll() error = %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("ListAll() len = %d, want 3", len(list))
	}
	if list[0].Nickname != "alice" || list[1].Nickname != "bob" || list[2].Nickname != "charlie" {
		t.Errorf("ListAll() order = [%s, %s, %s], want [alice, bob, charlie]",
			list[0].Nickname, list[1].Nickname, list[2].Nickname)
	}
}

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
