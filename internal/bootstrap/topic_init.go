package bootstrap

import (
	"net/http"

	"social-network/internal/core/middleware"
	localstorage "social-network/internal/infra/storage/local"
	"social-network/internal/platform/database"
	"social-network/internal/platform/eventbus"
	topiccommands "social-network/internal/topic/commands"
	topicqueries "social-network/internal/topic/queries"
	topicstore "social-network/internal/topic/store"
	topictransport "social-network/internal/topic/transport"
	userstore "social-network/internal/user/store"
)

func initTopic(db database.DB, bus eventbus.EventBus) *topictransport.Handler {
	store := topicstore.NewSQLiteStore(db)
	img := localstorage.NewLocalStorage()
	users := userstore.NewSQLiteStore(db)

	extractUser := func(r *http.Request) (string, bool) {
		uid := middleware.GetUserIDFromContext(r)
		if uid == "" {
			return "", false
		}
		return uid, true
	}

	return topictransport.NewHandler(
		extractUser,
		topiccommands.NewCreateTopicHandler(store, img),
		topiccommands.NewUpdateTopicHandler(store, img),
		topiccommands.NewDeleteTopicHandler(store, bus, img),
		topiccommands.NewCastVoteHandler(store, bus, users),
		// we need to add a deleteVote Handler the command is ready we just need to wire it
		topicqueries.NewGetFeedResolver(store),
		topicqueries.NewGetTopicResolver(store),
		topicqueries.NewGetTopicsByUserResolver(store),
		topicqueries.NewGetTopicsByGroupResolver(store),
		topicqueries.NewGetVoteCountsResolver(store),
	)
}
