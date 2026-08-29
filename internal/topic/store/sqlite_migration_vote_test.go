package store

import (
	"context"
	"errors"
	"testing"

	"social-network/internal/topic"
)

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
