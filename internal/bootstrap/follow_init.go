package bootstrap

import (
	"net/http"

	"social-network/internal/core/middleware"
	"social-network/internal/follow"
	followcommands "social-network/internal/follow/commands"
	followqueries "social-network/internal/follow/queries"
	followstore "social-network/internal/follow/store"
	followtransport "social-network/internal/follow/transport"
	"social-network/internal/platform/database"
	"social-network/internal/platform/eventbus"
	userstore "social-network/internal/user/store"
)

func initFollow(db database.DB, bus eventbus.EventBus) *followtransport.Handler {
	store := followstore.NewSQLiteStore(db)
	privacy := &follow.PrivacyStub{}
	users := userstore.NewSQLiteStore(db)

	extractUser := func(r *http.Request) (string, bool) {
		uid := middleware.GetUserIDFromContext(r)
		if uid == "" {
			return "", false
		}
		return uid, true
	}

	return followtransport.NewHandler(
		extractUser,
		followcommands.NewFollowUserHandler(store, privacy, bus, users),
		followcommands.NewUnfollowUserHandler(store, bus, users),
		followcommands.NewAcceptRequestHandler(store, bus, users),
		followcommands.NewDeclineRequestHandler(store, bus, users),
		followqueries.NewGetFollowersResolver(store),
		followqueries.NewGetFollowingResolver(store),
		followqueries.NewGetPendingRequestsResolver(store),
		followqueries.NewAreConnectedResolver(store),
	)
}
