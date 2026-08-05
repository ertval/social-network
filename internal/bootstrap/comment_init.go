package bootstrap

import (
	"net/http"

	commentcommands "social-network/internal/comment/commands"
	commentqueries "social-network/internal/comment/queries"
	commentstore "social-network/internal/comment/store"
	commenttransport "social-network/internal/comment/transport"
	"social-network/internal/core/middleware"
	"social-network/internal/platform/database"
	"social-network/internal/platform/eventbus"
	topicstore "social-network/internal/topic/store"
	userstore "social-network/internal/user/store"
)

func initComment(db database.DB, bus eventbus.EventBus) *commenttransport.Handler {
	store := commentstore.NewSQLiteStore(db)
	users := userstore.NewSQLiteStore(db)
	topics := topicstore.NewSQLiteStore(db)

	extractUser := func(r *http.Request) (string, bool) {
		uid := middleware.GetUserIDFromContext(r)
		if uid == "" {
			return "", false
		}
		return uid, true
	}

	return commenttransport.NewHandler(
		extractUser,
		commentcommands.NewCreateCommentHandler(store, bus, users, topics),
		commentcommands.NewUpdateCommentHandler(store),
		commentcommands.NewDeleteCommentHandler(store, bus, topics, users),
		commentcommands.NewCastCommentVoteHandler(store, bus, users),
		commentcommands.NewDeleteCommentVoteHandler(store, bus),
		commentqueries.NewGetCommentByIDResolver(store),
		commentqueries.NewGetCommentByIDWithVotesResolver(store),
		commentqueries.NewGetCommentsByTopicResolver(store),
		commentqueries.NewGetCommentsByTopicWithVotesResolver(store),
		commentqueries.NewGetVoteCountsResolver(store),
	)
}
