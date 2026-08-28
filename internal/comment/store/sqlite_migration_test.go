package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"social-network/internal/comment"

	_ "github.com/mattn/go-sqlite3"
)

func setupCommentMigrationDB(t *testing.T) *sql.DB {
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

		CREATE TABLE IF NOT EXISTS topics (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id TEXT NOT NULL,
			title TEXT NOT NULL,
			content TEXT NOT NULL,
			image_path TEXT,
			visibility INTEGER NOT NULL DEFAULT 0,
			group_id TEXT,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP,
			FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
		);

		CREATE TABLE IF NOT EXISTS comments (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id TEXT NOT NULL,
			topic_id INTEGER NOT NULL,
			content TEXT NOT NULL,
			image_path TEXT,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP,
			FOREIGN KEY(topic_id) REFERENCES topics(id) ON DELETE CASCADE,
			FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
		);

		CREATE TABLE IF NOT EXISTS votes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id TEXT NOT NULL,
			topic_id INTEGER,
			comment_id INTEGER,
			reaction_type INTEGER NOT NULL CHECK(reaction_type IN (-1, 1)),
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(user_id, topic_id),
			UNIQUE(user_id, comment_id),
			FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE,
			FOREIGN KEY(topic_id) REFERENCES topics(id) ON DELETE CASCADE,
			FOREIGN KEY(comment_id) REFERENCES comments(id) ON DELETE CASCADE
		);
	`)
	if err != nil {
		t.Fatalf("failed to create comment migration schema: %v", err)
	}

	return db
}

func seedCommentMigrationData(t *testing.T, db *sql.DB) {
	t.Helper()
	_, err := db.ExecContext(context.Background(), `
		INSERT INTO users (id, email, password_hash, first_name, last_name, username)
		VALUES
			('user-1', 'user1@example.com', 'hash', 'User', 'One', 'user1'),
			('user-2', 'user2@example.com', 'hash', 'User', 'Two', 'user2'),
			('user-3', 'user3@example.com', 'hash', 'User', 'Three', 'user3');

		INSERT INTO topics (id, user_id, title, content)
		VALUES
			(10, 'user-1', 'First Topic', 'Topic Content'),
			(20, 'user-2', 'Second Topic', 'Topic Content 2');
	`)
	if err != nil {
		t.Fatalf("seedCommentMigrationData failed: %v", err)
	}
}

func TestCommentMigration_CreateComment_SuccessAndNullImage(t *testing.T) {
	db := setupCommentMigrationDB(t)
	defer db.Close()
	seedCommentMigrationData(t, db)

	s := NewSQLiteStore(db)
	ctx := context.Background()

	// 1. Comment with image
	c1 := &comment.Comment{
		TopicID:   10,
		UserID:    "user-2",
		Content:   "Great post!",
		ImagePath: "/uploads/comments/reply1.png",
	}
	if err := s.CreateComment(ctx, c1); err != nil {
		t.Fatalf("CreateComment() error = %v", err)
	}
	if c1.ID <= 0 {
		t.Errorf("ID = %d, want > 0", c1.ID)
	}
	if c1.CreatedAt.IsZero() {
		t.Error("CreatedAt is zero")
	}

	got, err := s.GetCommentByID(ctx, c1.ID)
	if err != nil {
		t.Fatalf("GetCommentByID() error = %v", err)
	}
	if got.Content != "Great post!" || got.ImagePath != "/uploads/comments/reply1.png" || got.TopicID != 10 || got.UserID != "user-2" {
		t.Errorf("GetCommentByID() returned %+v", got)
	}

	// 2. Comment with empty image path
	c2 := &comment.Comment{
		TopicID: 10,
		UserID:  "user-3",
		Content: "Text only reply",
	}
	if err := s.CreateComment(ctx, c2); err != nil { //nolint:govet
		t.Fatalf("CreateComment(null image) error = %v", err)
	}
	got2, err := s.GetCommentByID(ctx, c2.ID)
	if err != nil {
		t.Fatalf("GetCommentByID() error = %v", err)
	}
	if got2.ImagePath != "" {
		t.Errorf("ImagePath = %q, want empty string", got2.ImagePath)
	}
	// Not-found plain GetCommentByID
	if _, err := s.GetCommentByID(ctx, 99999); !errors.Is(err, comment.ErrCommentNotFound) {
		t.Errorf("GetCommentByID(nonexistent) error = %v, want ErrCommentNotFound", err)
	}
}

func TestCommentMigration_UpdateComment_SuccessAndNotFound(t *testing.T) {
	db := setupCommentMigrationDB(t)
	defer db.Close()
	seedCommentMigrationData(t, db)

	s := NewSQLiteStore(db)
	ctx := context.Background()

	c := &comment.Comment{
		TopicID: 10,
		UserID:  "user-1",
		Content: "Initial text",
	}
	if err := s.CreateComment(ctx, c); err != nil {
		t.Fatalf("CreateComment() error = %v", err)
	}

	// Update by owner
	c.Content = "Edited text"
	c.ImagePath = "/uploads/new_comment.png"
	if err := s.UpdateComment(ctx, c); err != nil {
		t.Fatalf("UpdateComment() error = %v", err)
	}

	got, err := s.GetCommentByID(ctx, c.ID)
	if err != nil {
		t.Fatalf("GetCommentByID() error = %v", err)
	}
	if got.Content != "Edited text" || got.ImagePath != "/uploads/new_comment.png" {
		t.Errorf("Updated fields mismatch: content=%q, img=%q", got.Content, got.ImagePath)
	}

	// Update by non-owner
	wrongOwner := &comment.Comment{
		ID:      c.ID,
		UserID:  "user-2",
		Content: "Hacked comment",
	}
	err = s.UpdateComment(ctx, wrongOwner)
	if err == nil || !errors.Is(err, comment.ErrCommentNotFound) {
		t.Errorf("UpdateComment(wrong owner) error = %v, want %v", err, comment.ErrCommentNotFound)
	}

	// Update nonexistent
	missing := &comment.Comment{
		ID:      99999,
		UserID:  "user-1",
		Content: "Ghost",
	}
	err = s.UpdateComment(ctx, missing)
	if err == nil || !errors.Is(err, comment.ErrCommentNotFound) {
		t.Errorf("UpdateComment(missing) error = %v, want %v", err, comment.ErrCommentNotFound)
	}
}

func TestCommentMigration_DeleteComment_SuccessAndNotFound(t *testing.T) {
	db := setupCommentMigrationDB(t)
	defer db.Close()
	seedCommentMigrationData(t, db)

	s := NewSQLiteStore(db)
	ctx := context.Background()

	c := &comment.Comment{
		TopicID: 10,
		UserID:  "user-1",
		Content: "To be deleted",
	}
	if err := s.CreateComment(ctx, c); err != nil {
		t.Fatalf("CreateComment() error = %v", err)
	}

	// Delete by wrong owner fails
	err := s.DeleteComment(ctx, "user-2", c.ID)
	if err == nil || !errors.Is(err, comment.ErrCommentNotFound) {
		t.Errorf("DeleteComment(wrong owner) error = %v, want %v", err, comment.ErrCommentNotFound)
	}

	// Delete by owner succeeds
	if err := s.DeleteComment(ctx, "user-1", c.ID); err != nil { //nolint:govet
		t.Fatalf("DeleteComment(owner) error = %v", err)
	}

	// Verify not found
	_, err = s.GetCommentByID(ctx, c.ID)
	if err == nil || !errors.Is(err, comment.ErrCommentNotFound) {
		t.Errorf("GetCommentByID(deleted) error = %v, want %v", err, comment.ErrCommentNotFound)
	}
}

func TestCommentMigration_GetCommentByIDWithVotes(t *testing.T) {
	db := setupCommentMigrationDB(t)
	defer db.Close()
	seedCommentMigrationData(t, db)

	s := NewSQLiteStore(db)
	ctx := context.Background()

	c := &comment.Comment{
		TopicID: 10,
		UserID:  "user-1",
		Content: "Check my votes",
	}
	if err := s.CreateComment(ctx, c); err != nil {
		t.Fatalf("CreateComment() error = %v", err)
	}

	// Add votes: user-2 upvotes (+1), user-3 downvotes (-1)
	if _, err := s.CastCommentVote(ctx, "user-2", c.ID, 1); err != nil {
		t.Fatalf("CastCommentVote(user-2) error = %v", err)
	}
	if _, err := s.CastCommentVote(ctx, "user-3", c.ID, -1); err != nil {
		t.Fatalf("CastCommentVote(user-3) error = %v", err)
	}

	// Query without userID (anonymous)
	got, err := s.GetCommentByIDWithVotes(ctx, c.ID, nil)
	if err != nil {
		t.Fatalf("GetCommentByIDWithVotes(nil) error = %v", err)
	}
	if got.UpvoteCount != 1 || got.DownvoteCount != 1 || got.VoteScore != 0 {
		t.Errorf("votes = (up:%d, down:%d, score:%d), want (1, 1, 0)",
			got.UpvoteCount, got.DownvoteCount, got.VoteScore)
	}
	if got.UserVote != nil {
		t.Errorf("UserVote for anonymous = %v, want nil", got.UserVote)
	}

	// Query with user-2 (should show UserVote = 1)
	u2 := "user-2"
	gotU2, err := s.GetCommentByIDWithVotes(ctx, c.ID, &u2)
	if err != nil {
		t.Fatalf("GetCommentByIDWithVotes(user-2) error = %v", err)
	}
	if gotU2.UserVote == nil || *gotU2.UserVote != 1 {
		t.Errorf("UserVote for user-2 = %v, want 1", gotU2.UserVote)
	}

	// Query nonexistent comment
	_, err = s.GetCommentByIDWithVotes(ctx, 99999, nil)
	if err == nil || !errors.Is(err, comment.ErrCommentNotFound) {
		t.Errorf("GetCommentByIDWithVotes(nonexistent) error = %v, want %v", err, comment.ErrCommentNotFound)
	}
}

func TestCommentMigration_GetCommentsByTopicID_And_WithVotes(t *testing.T) {
	db := setupCommentMigrationDB(t)
	defer db.Close()
	seedCommentMigrationData(t, db)

	s := NewSQLiteStore(db)
	ctx := context.Background()

	c1 := &comment.Comment{TopicID: 10, UserID: "user-1", Content: "Comment 1"}
	_ = s.CreateComment(ctx, c1)
	time.Sleep(10 * time.Millisecond)
	c2 := &comment.Comment{TopicID: 10, UserID: "user-2", Content: "Comment 2"}
	_ = s.CreateComment(ctx, c2)

	// Another topic's comment
	c3 := &comment.Comment{TopicID: 20, UserID: "user-3", Content: "Comment on topic 20"}
	_ = s.CreateComment(ctx, c3)

	// GetCommentsByTopicID for topic 10
	list, err := s.GetCommentsByTopicID(ctx, 10)
	if err != nil {
		t.Fatalf("GetCommentsByTopicID() error = %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("GetCommentsByTopicID(10) len = %d, want 2", len(list))
	}
	if list[0].Content != "Comment 1" || list[1].Content != "Comment 2" {
		t.Errorf("list order = [%s, %s], want [Comment 1, Comment 2]", list[0].Content, list[1].Content)
	}

	// Vote on c1
	_, _ = s.CastCommentVote(ctx, "user-3", c1.ID, 1)

	u3 := "user-3"
	listWithVotes, err := s.GetCommentsByTopicIDWithVotes(ctx, 10, &u3)
	if err != nil {
		t.Fatalf("GetCommentsByTopicIDWithVotes() error = %v", err)
	}
	if len(listWithVotes) != 2 {
		t.Fatalf("listWithVotes len = %d, want 2", len(listWithVotes))
	}
	if listWithVotes[0].UpvoteCount != 1 || listWithVotes[0].VoteScore != 1 {
		t.Errorf("c1 Upvotes=%d, Score=%d, want 1, 1", listWithVotes[0].UpvoteCount, listWithVotes[0].VoteScore)
	}
	if listWithVotes[0].UserVote == nil || *listWithVotes[0].UserVote != 1 {
		t.Errorf("c1 UserVote = %v, want 1", listWithVotes[0].UserVote)
	}
}

func TestCommentMigration_CastVote_Toggle_DeleteVote(t *testing.T) {
	db := setupCommentMigrationDB(t)
	defer db.Close()
	seedCommentMigrationData(t, db)

	s := NewSQLiteStore(db)
	ctx := context.Background()

	c := &comment.Comment{TopicID: 10, UserID: "user-1", Content: "Vote test"}
	_ = s.CreateComment(ctx, c)

	// 1. Cast Upvote (+1)
	change, err := s.CastCommentVote(ctx, "user-2", c.ID, 1)
	if err != nil {
		t.Fatalf("CastCommentVote(+1) error = %v", err)
	}
	if change != comment.VoteChangeAdded {
		t.Errorf("change = %v, want VoteChangeAdded", change)
	}

	counts, err := s.GetVoteCounts(ctx, c.ID)
	if err != nil {
		t.Fatalf("GetVoteCounts() error = %v", err)
	}
	if counts.Upvotes != 1 || counts.Downvotes != 0 || counts.Score != 1 {
		t.Errorf("counts = %+v, want up=1, down=0, score=1", counts)
	}

	// 2. Cast Upvote again -> toggle off
	change, err = s.CastCommentVote(ctx, "user-2", c.ID, 1)
	if err != nil {
		t.Fatalf("CastCommentVote(+1 toggle) error = %v", err)
	}
	if change != comment.VoteChangeRemoved {
		t.Errorf("change = %v, want VoteChangeRemoved", change)
	}

	counts, _ = s.GetVoteCounts(ctx, c.ID)
	if counts.Upvotes != 0 || counts.Score != 0 {
		t.Errorf("counts after toggle = %+v, want up=0, score=0", counts)
	}

	// 3. Cast Downvote (-1)
	change, err = s.CastCommentVote(ctx, "user-2", c.ID, -1)
	if err != nil {
		t.Fatalf("CastCommentVote(-1) error = %v", err)
	}
	if change != comment.VoteChangeAdded {
		t.Errorf("change = %v, want VoteChangeAdded", change)
	}

	counts, _ = s.GetVoteCounts(ctx, c.ID)
	if counts.Downvotes != 1 || counts.Score != -1 {
		t.Errorf("counts after downvote = %+v, want down=1, score=-1", counts)
	}

	// 4. Delete vote
	if err := s.DeleteCommentVote(ctx, "user-2", c.ID); err != nil { //nolint:govet
		t.Fatalf("DeleteCommentVote() error = %v", err)
	}
	counts, _ = s.GetVoteCounts(ctx, c.ID)
	if counts.Downvotes != 0 || counts.Score != 0 {
		t.Errorf("counts after DeleteCommentVote = %+v, want down=0, score=0", counts)
	}

	// Delete nonexistent vote
	err = s.DeleteCommentVote(ctx, "user-2", c.ID)
	if err == nil || !errors.Is(err, comment.ErrVoteNotFound) {
		t.Errorf("DeleteCommentVote(nonexistent) error = %v, want %v", err, comment.ErrVoteNotFound)
	}
}

func TestCommentMigration_GetCommentCount(t *testing.T) {
	db := setupCommentMigrationDB(t)
	defer db.Close()
	seedCommentMigrationData(t, db)

	s := NewSQLiteStore(db)
	ctx := context.Background()

	// user-1 creates 2 comments across different topics
	_ = s.CreateComment(ctx, &comment.Comment{TopicID: 10, UserID: "user-1", Content: "C1"})
	_ = s.CreateComment(ctx, &comment.Comment{TopicID: 20, UserID: "user-1", Content: "C2"})
	// user-2 creates 1 comment
	_ = s.CreateComment(ctx, &comment.Comment{TopicID: 10, UserID: "user-2", Content: "C3"})

	count1, err := s.GetCommentCount(ctx, "user-1")
	if err != nil {
		t.Fatalf("GetCommentCount(user-1) error = %v", err)
	}
	if count1 != 2 {
		t.Errorf("GetCommentCount(user-1) = %d, want 2", count1)
	}

	count2, err := s.GetCommentCount(ctx, "user-2")
	if err != nil {
		t.Fatalf("GetCommentCount(user-2) error = %v", err)
	}
	if count2 != 1 {
		t.Errorf("GetCommentCount(user-2) = %d, want 1", count2)
	}
}
