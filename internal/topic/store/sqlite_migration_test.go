package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"social-network/internal/topic"

	_ "github.com/mattn/go-sqlite3"
)

func setupTopicMigrationDB(t *testing.T) *sql.DB {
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

		CREATE TABLE IF NOT EXISTS topic_allowed_users (
			topic_id INTEGER NOT NULL,
			user_id TEXT NOT NULL,
			PRIMARY KEY(topic_id, user_id),
			FOREIGN KEY(topic_id) REFERENCES topics(id) ON DELETE CASCADE,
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

		CREATE TABLE IF NOT EXISTS follows (
			follower_id TEXT NOT NULL,
			followee_id TEXT NOT NULL,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY(follower_id, followee_id),
			FOREIGN KEY(follower_id) REFERENCES users(id) ON DELETE CASCADE,
			FOREIGN KEY(followee_id) REFERENCES users(id) ON DELETE CASCADE
		);
	`)
	if err != nil {
		t.Fatalf("failed to create topic migration schema: %v", err)
	}

	return db
}

func seedTopicUsers(t *testing.T, db *sql.DB) {
	t.Helper()
	_, err := db.ExecContext(context.Background(), `
		INSERT INTO users (id, email, password_hash, first_name, last_name, username, is_private)
		VALUES
			('author-1', 'author@example.com', 'hash', 'Author', 'One', 'author1', 0),
			('follower-1', 'follower@example.com', 'hash', 'Follower', 'One', 'follower1', 0),
			('other-1', 'other@example.com', 'hash', 'Other', 'One', 'other1', 0);

		INSERT INTO follows (follower_id, followee_id) VALUES ('follower-1', 'author-1');
	`)
	if err != nil {
		t.Fatalf("seed topic users: %v", err)
	}
}

func TestTopicMigration_CreateTopic_PublicAndPrivate(t *testing.T) {
	db := setupTopicMigrationDB(t)
	defer db.Close()
	seedTopicUsers(t, db)

	s := NewSQLiteStore(db)
	ctx := context.Background()

	// Public topic
	publicTopic := &topic.Topic{
		UserID:     "author-1",
		Title:      "Public Title",
		Content:    "Public Content",
		ImagePath:  "/uploads/public.png",
		Visibility: topic.VisibilityPublic,
	}
	if err := s.CreateTopic(ctx, publicTopic, nil); err != nil {
		t.Fatalf("CreateTopic(public) error = %v", err)
	}
	if publicTopic.ID <= 0 {
		t.Errorf("ID = %d, want > 0", publicTopic.ID)
	}
	if publicTopic.CreatedAt.IsZero() {
		t.Error("CreatedAt is zero")
	}

	// Private topic with allowed users
	privateTopic := &topic.Topic{
		UserID:     "author-1",
		Title:      "Private Title",
		Content:    "Private Content",
		Visibility: topic.VisibilityPrivate,
	}
	if err := s.CreateTopic(ctx, privateTopic, []string{"follower-1"}); err != nil {
		t.Fatalf("CreateTopic(private) error = %v", err)
	}

	authorID := "author-1"
	got, err := s.GetTopicByID(ctx, privateTopic.ID, &authorID)
	if err != nil {
		t.Fatalf("GetTopicByID(private by author) error = %v", err)
	}
	if len(got.AllowedUsers) != 1 || got.AllowedUsers[0] != "follower-1" {
		t.Errorf("AllowedUsers = %v, want ['follower-1']", got.AllowedUsers)
	}
}

func TestTopicMigration_UpdateTopic_SuccessAndNotFound(t *testing.T) {
	db := setupTopicMigrationDB(t)
	defer db.Close()
	seedTopicUsers(t, db)

	s := NewSQLiteStore(db)
	ctx := context.Background()

	top := &topic.Topic{
		UserID:     "author-1",
		Title:      "Old Title",
		Content:    "Old Content",
		Visibility: topic.VisibilityPublic,
	}
	if err := s.CreateTopic(ctx, top, nil); err != nil {
		t.Fatalf("CreateTopic() error = %v", err)
	}

	top.Title = "New Title"
	top.Content = "New Content"
	top.ImagePath = "/uploads/new.jpg"
	top.Visibility = topic.VisibilityPrivate
	if err := s.UpdateTopic(ctx, top, []string{"follower-1"}); err != nil {
		t.Fatalf("UpdateTopic() error = %v", err)
	}

	authorID := "author-1"
	got, err := s.GetTopicByID(ctx, top.ID, &authorID)
	if err != nil {
		t.Fatalf("GetTopicByID() error = %v", err)
	}
	if got.Title != "New Title" || got.Content != "New Content" || got.ImagePath != "/uploads/new.jpg" {
		t.Errorf("Updated fields mismatch: got title=%q, content=%q, img=%q", got.Title, got.Content, got.ImagePath)
	}
	if got.Visibility != topic.VisibilityPrivate {
		t.Errorf("Visibility = %v, want Private", got.Visibility)
	}

	// Update by non-owner
	wrongOwner := &topic.Topic{
		ID:         top.ID,
		UserID:     "other-1",
		Title:      "Hacked",
		Content:    "Hacked",
		Visibility: topic.VisibilityPublic,
	}
	err = s.UpdateTopic(ctx, wrongOwner, nil)
	if err == nil || !errors.Is(err, topic.ErrTopicNotFound) {
		t.Errorf("UpdateTopic(wrong owner) error = %v, want %v", err, topic.ErrTopicNotFound)
	}
}

func TestTopicMigration_DeleteTopic_SuccessAndNotFound(t *testing.T) {
	db := setupTopicMigrationDB(t)
	defer db.Close()
	seedTopicUsers(t, db)

	s := NewSQLiteStore(db)
	ctx := context.Background()

	top := &topic.Topic{
		UserID:     "author-1",
		Title:      "To Delete",
		Content:    "Content",
		Visibility: topic.VisibilityPublic,
	}
	if err := s.CreateTopic(ctx, top, nil); err != nil {
		t.Fatalf("CreateTopic() error = %v", err)
	}

	// Delete by non-owner fails
	err := s.DeleteTopic(ctx, "other-1", top.ID)
	if err == nil || !errors.Is(err, topic.ErrTopicNotFound) {
		t.Errorf("DeleteTopic(non-owner) error = %v, want %v", err, topic.ErrTopicNotFound)
	}

	// Delete by owner succeeds
	if err := s.DeleteTopic(ctx, "author-1", top.ID); err != nil { //nolint:govet
		t.Fatalf("DeleteTopic(owner) error = %v", err)
	}

	// Verify not found
	_, err = s.GetTopicByID(ctx, top.ID, nil)
	if err == nil || !errors.Is(err, topic.ErrTopicNotFound) {
		t.Errorf("GetTopicByID(deleted) error = %v, want %v", err, topic.ErrTopicNotFound)
	}
}

func TestTopicMigration_GetTopicByID_Visibility(t *testing.T) {
	db := setupTopicMigrationDB(t)
	defer db.Close()
	seedTopicUsers(t, db)

	s := NewSQLiteStore(db)
	ctx := context.Background()

	// 1. Public topic
	publicTop := &topic.Topic{UserID: "author-1", Title: "Pub", Content: "Pub", Visibility: topic.VisibilityPublic}
	_ = s.CreateTopic(ctx, publicTop, nil)

	// Visible to nil (anonymous), author, follower, and other
	for _, viewer := range []*string{nil, strPtr("author-1"), strPtr("follower-1"), strPtr("other-1")} {
		got, err := s.GetTopicByID(ctx, publicTop.ID, viewer)
		if err != nil || got == nil {
			t.Errorf("GetTopicByID(public, viewer=%v) error = %v", viewer, err)
		}
	}

	// 2. Followers-only topic
	folTop := &topic.Topic{UserID: "author-1", Title: "Fol", Content: "Fol", Visibility: topic.VisibilityFollowers}
	_ = s.CreateTopic(ctx, folTop, nil)

	// Visible to author and follower
	if _, err := s.GetTopicByID(ctx, folTop.ID, strPtr("author-1")); err != nil {
		t.Errorf("author cannot view followers topic: %v", err)
	}
	if _, err := s.GetTopicByID(ctx, folTop.ID, strPtr("follower-1")); err != nil {
		t.Errorf("follower cannot view followers topic: %v", err)
	}

	// Invisible to non-follower and anonymous
	if _, err := s.GetTopicByID(ctx, folTop.ID, strPtr("other-1")); !errors.Is(err, topic.ErrTopicNotFound) {
		t.Errorf("other-1 should get ErrTopicNotFound, got %v", err)
	}
	if _, err := s.GetTopicByID(ctx, folTop.ID, nil); !errors.Is(err, topic.ErrTopicNotFound) {
		t.Errorf("anonymous should get ErrTopicNotFound, got %v", err)
	}

	// 3. Private topic (allowed users only who also follow)
	privTop := &topic.Topic{UserID: "author-1", Title: "Priv", Content: "Priv", Visibility: topic.VisibilityPrivate}
	_ = s.CreateTopic(ctx, privTop, []string{"follower-1"})

	// Author and allowed follower can view
	if _, err := s.GetTopicByID(ctx, privTop.ID, strPtr("author-1")); err != nil {
		t.Errorf("author cannot view private topic: %v", err)
	}
	if _, err := s.GetTopicByID(ctx, privTop.ID, strPtr("follower-1")); err != nil {
		t.Errorf("allowed follower cannot view private topic: %v", err)
	}

	// Non-allowed other-1 cannot view
	if _, err := s.GetTopicByID(ctx, privTop.ID, strPtr("other-1")); !errors.Is(err, topic.ErrTopicNotFound) {
		t.Errorf("other-1 should get ErrTopicNotFound on private topic, got %v", err)
	}

	// 4. Private topic with is_private author — unfollow revokes access (visibilityGuard f2 check)
	// Make author private
	if _, err := db.ExecContext(ctx, `UPDATE users SET is_private=1 WHERE id='author-1'`); err != nil {
		t.Fatalf("set author private: %v", err)
	}
	// Still visible to follower-1 who follows author
	if _, err := s.GetTopicByID(ctx, privTop.ID, strPtr("follower-1")); err != nil {
		t.Errorf("allowed follower should still view private topic when author is_private=1 and following: %v", err)
	}
	// Remove follow relationship — allowed user but not follower should be denied
	if _, err := db.ExecContext(ctx, `DELETE FROM follows WHERE follower_id='follower-1' AND followee_id='author-1'`); err != nil {
		t.Fatalf("delete follow: %v", err)
	}
	if _, err := s.GetTopicByID(ctx, privTop.ID, strPtr("follower-1")); !errors.Is(err, topic.ErrTopicNotFound) {
		t.Errorf("allowed user unfollowed author (is_private=1) should get ErrTopicNotFound, got %v", err)
	}
}

func TestTopicMigration_GetImagePathFromTopicID(t *testing.T) {
	db := setupTopicMigrationDB(t)
	defer db.Close()
	seedTopicUsers(t, db)

	s := NewSQLiteStore(db)
	ctx := context.Background()

	top := &topic.Topic{
		UserID:     "author-1",
		Title:      "Image Post",
		Content:    "With Image",
		ImagePath:  "/images/pic.png",
		Visibility: topic.VisibilityPublic,
	}
	_ = s.CreateTopic(ctx, top, nil)

	img, err := s.GetImagePathFromTopicID(ctx, top.ID, "author-1")
	if err != nil {
		t.Fatalf("GetImagePathFromTopicID() error = %v", err)
	}
	if img != "/images/pic.png" {
		t.Errorf("image path = %q, want /images/pic.png", img)
	}
	// Not-found topic
	if _, err := s.GetImagePathFromTopicID(ctx, 99999, "author-1"); !errors.Is(err, topic.ErrTopicNotFound) {
		t.Errorf("GetImagePathFromTopicID(nonexistent) error = %v, want ErrTopicNotFound", err)
	}
	// Wrong owner
	if _, err := s.GetImagePathFromTopicID(ctx, top.ID, "other-1"); !errors.Is(err, topic.ErrTopicNotFound) {
		t.Errorf("GetImagePathFromTopicID(wrong owner) error = %v, want ErrTopicNotFound", err)
	}
}

func TestTopicMigration_GetFeed_And_TopicsByUserID(t *testing.T) {
	db := setupTopicMigrationDB(t)
	defer db.Close()
	seedTopicUsers(t, db)

	s := NewSQLiteStore(db)
	ctx := context.Background()

	top1 := &topic.Topic{UserID: "author-1", Title: "Post Alpha", Content: "Hello world", Visibility: topic.VisibilityPublic}
	top2 := &topic.Topic{UserID: "author-1", Title: "Post Beta", Content: "Followers only news", Visibility: topic.VisibilityFollowers}
	top3 := &topic.Topic{UserID: "author-1", Title: "Post Gamma", Content: "Secret project", Visibility: topic.VisibilityPrivate}

	_ = s.CreateTopic(ctx, top1, nil)
	_ = s.CreateTopic(ctx, top2, nil)
	_ = s.CreateTopic(ctx, top3, []string{"follower-1"})

	// Author feed: sees all 3
	feed, total, err := s.GetFeed(ctx, "author-1", 1, 10, "created_at", "DESC", "")
	if err != nil {
		t.Fatalf("GetFeed(author-1) error = %v", err)
	}
	if total != 3 || len(feed) != 3 {
		t.Errorf("author feed total = %d, len = %d, want 3", total, len(feed))
	}

	// Follower feed: sees public (top1) + followers (top2) + private allowed (top3)
	feed, total, err = s.GetFeed(ctx, "follower-1", 1, 10, "created_at", "DESC", "")
	if err != nil {
		t.Fatalf("GetFeed(follower-1) error = %v", err)
	}
	if total != 3 || len(feed) != 3 {
		t.Errorf("follower feed total = %d, len = %d, want 3", total, len(feed))
	}

	// Other feed: sees only public (top1)
	feed, total, err = s.GetFeed(ctx, "other-1", 1, 10, "created_at", "DESC", "")
	if err != nil {
		t.Fatalf("GetFeed(other-1) error = %v", err)
	}
	if total != 1 || len(feed) != 1 {
		t.Errorf("other feed total = %d, len = %d, want 1", total, len(feed))
	}

	// Filter by title
	feed, total, err = s.GetFeed(ctx, "author-1", 1, 10, "created_at", "DESC", "Alpha")
	if err != nil {
		t.Fatalf("GetFeed(filter=Alpha) error = %v", err)
	}
	if total != 1 || len(feed) != 1 || feed[0].Title != "Post Alpha" {
		t.Errorf("filtered feed total=%d, want 1 ('Post Alpha')", total)
	}

	// GetTopicsByUserID for author-1 requested by other-1
	userTopics, total, err := s.GetTopicsByUserID(ctx, "author-1", "other-1", 1, 10)
	if err != nil {
		t.Fatalf("GetTopicsByUserID() error = %v", err)
	}
	if total != 1 || len(userTopics) != 1 {
		t.Errorf("GetTopicsByUserID(other requester) total = %d, want 1", total)
	}
}

func TestTopicMigration_GetTopicsByGroupID(t *testing.T) {
	db := setupTopicMigrationDB(t)
	defer db.Close()
	seedTopicUsers(t, db)

	s := NewSQLiteStore(db)
	ctx := context.Background()

	grp := "group-xyz"
	grpTopic := &topic.Topic{
		UserID:     "author-1",
		GroupID:    &grp,
		Title:      "Group Post",
		Content:    "Group Content",
		Visibility: topic.VisibilityPublic,
	}
	_ = s.CreateTopic(ctx, grpTopic, nil)

	groupPosts, total, err := s.GetTopicsByGroupID(ctx, "group-xyz", 1, 10)
	if err != nil {
		t.Fatalf("GetTopicsByGroupID() error = %v", err)
	}
	if total != 1 || len(groupPosts) != 1 {
		t.Errorf("GetTopicsByGroupID() total = %d, len = %d, want 1", total, len(groupPosts))
	}

	// Group posts must not appear in main feed
	feed, total, err := s.GetFeed(ctx, "author-1", 1, 10, "created_at", "DESC", "")
	if err != nil {
		t.Fatalf("GetFeed() error = %v", err)
	}
	if total != 0 || len(feed) != 0 {
		t.Errorf("GetFeed() returned group posts, total = %d, len = %d, want 0", total, len(feed))
	}
}

func TestTopicMigration_CastVote_Toggle_DeleteVote(t *testing.T) {
	db := setupTopicMigrationDB(t)
	defer db.Close()
	seedTopicUsers(t, db)

	s := NewSQLiteStore(db)
	ctx := context.Background()

	top := &topic.Topic{
		UserID:     "author-1",
		Title:      "Votable",
		Content:    "Vote on me",
		Visibility: topic.VisibilityPublic,
	}
	_ = s.CreateTopic(ctx, top, nil)

	// 1. Cast Upvote (+1)
	change, err := s.CastVote(ctx, "follower-1", top.ID, 1)
	if err != nil {
		t.Fatalf("CastVote(+1) error = %v", err)
	}
	if change != topic.VoteChangeAdded {
		t.Errorf("change = %v, want VoteChangeAdded", change)
	}

	counts, err := s.GetVoteCounts(ctx, top.ID)
	if err != nil {
		t.Fatalf("GetVoteCounts() error = %v", err)
	}
	if counts.Upvotes != 1 || counts.Downvotes != 0 || counts.Score != 1 {
		t.Errorf("counts = %+v, want up=1, down=0, score=1", counts)
	}

	// 2. Cast Upvote again -> toggle off
	change, err = s.CastVote(ctx, "follower-1", top.ID, 1)
	if err != nil {
		t.Fatalf("CastVote(+1 toggle) error = %v", err)
	}
	if change != topic.VoteChangeRemoved {
		t.Errorf("change = %v, want VoteChangeRemoved", change)
	}

	counts, _ = s.GetVoteCounts(ctx, top.ID)
	if counts.Upvotes != 0 || counts.Score != 0 {
		t.Errorf("counts after toggle = %+v, want up=0, score=0", counts)
	}

	// 3. Cast Downvote (-1)
	change, err = s.CastVote(ctx, "follower-1", top.ID, -1)
	if err != nil {
		t.Fatalf("CastVote(-1) error = %v", err)
	}
	if change != topic.VoteChangeAdded {
		t.Errorf("change = %v, want VoteChangeAdded", change)
	}
	counts, _ = s.GetVoteCounts(ctx, top.ID)
	if counts.Downvotes != 1 || counts.Score != -1 {
		t.Errorf("counts after downvote = %+v, want down=1, score=-1", counts)
	}

	// 4. Delete vote
	if err := s.DeleteVote(ctx, "follower-1", top.ID); err != nil { //nolint:govet
		t.Fatalf("DeleteVote() error = %v", err)
	}
	counts, _ = s.GetVoteCounts(ctx, top.ID)
	if counts.Downvotes != 0 || counts.Score != 0 {
		t.Errorf("counts after DeleteVote = %+v, want down=0, score=0", counts)
	}

	// Delete nonexistent vote
	err = s.DeleteVote(ctx, "follower-1", top.ID)
	if err == nil || !errors.Is(err, topic.ErrTopicNotFound) {
		t.Errorf("DeleteVote(nonexistent) error = %v, want %v", err, topic.ErrTopicNotFound)
	}
}

func TestTopicMigration_GetPostCount_And_GetVoteCount(t *testing.T) {
	db := setupTopicMigrationDB(t)
	defer db.Close()
	seedTopicUsers(t, db)

	s := NewSQLiteStore(db)
	ctx := context.Background()

	top1 := &topic.Topic{UserID: "author-1", Title: "P1", Content: "C1", Visibility: topic.VisibilityPublic}
	top2 := &topic.Topic{UserID: "author-1", Title: "P2", Content: "C2", Visibility: topic.VisibilityPublic}
	_ = s.CreateTopic(ctx, top1, nil)
	_ = s.CreateTopic(ctx, top2, nil)

	_, _ = s.CastVote(ctx, "author-1", top1.ID, 1)

	postCount, err := s.GetPostCount(ctx, "author-1")
	if err != nil {
		t.Fatalf("GetPostCount() error = %v", err)
	}
	if postCount != 2 {
		t.Errorf("GetPostCount() = %d, want 2", postCount)
	}

	voteCount, err := s.GetVoteCount(ctx, "author-1")
	if err != nil {
		t.Fatalf("GetVoteCount() error = %v", err)
	}
	if voteCount != 1 {
		t.Errorf("GetVoteCount() = %d, want 1", voteCount)
	}
}
