package bootstrap

import (
	"os"

	"social-network/internal/app"
	"social-network/internal/app/topics"
	chattransport "social-network/internal/chat/transport"
	commenttransport "social-network/internal/comment/transport"
	"social-network/internal/config"
	coresessionstore "social-network/internal/core/session/store"
	"social-network/internal/domain/session"
	eventtransport "social-network/internal/event/transport"
	followtransport "social-network/internal/follow/transport"
	grouptransport "social-network/internal/group/transport"
	"social-network/internal/infra/http/authcookies"
	"social-network/internal/infra/logger"
	"social-network/internal/infra/middleware"
	"social-network/internal/infra/realtime/notifications"
	"social-network/internal/infra/storage/sessionstore"
	"social-network/internal/infra/storage/sqlite"
	"social-network/internal/infra/ws"
	oauthtransport "social-network/internal/oauth/transport"
	pkgoauth "social-network/internal/pkg/oAuth"
	"social-network/internal/platform/database"
	"social-network/internal/platform/eventbus"
	topictransport "social-network/internal/topic/transport"
	usertransport "social-network/internal/user/transport"

	localstorage "social-network/internal/infra/storage/local"
)

type App struct {
	Services       app.Services
	User           *usertransport.Handler
	Follow         *followtransport.Handler
	Chat           *chattransport.Handler
	Comment        *commenttransport.Handler
	Topic          *topictransport.Handler
	Group          *grouptransport.Handler
	Event          *eventtransport.Handler
	OAuth          *oauthtransport.Handler
	LegacyOAuth    *pkgoauth.OAuth
	Notifier       *notifications.Notifier
	Hub            *ws.Hub
	Middlware      *middleware.Middleware
	SessionManager session.Manager
	CookieManager  *authcookies.Manager
	SessionStore   *coresessionstore.Store
	Logger         logger.Logger
	FileStorage    topics.FileStorageManager
}

func Bootstrap(db database.DB, cfg *config.ServerConfig) *App {
	hub := ws.NewHub()
	sessionManager := sessionstore.NewSessionManager(db, cfg.SessionManager)
	coreSession := &coreSessionAdapter{inner: sessionManager}
	cookieManager := authcookies.NewManager(cfg.SessionManager)
	coreSessionStore := coresessionstore.NewSessionStore(db, coresessionstore.WithExpiry(cfg.SessionManager.DefaultExpiry))
	mw := middleware.NewMiddleware(sessionManager, cookieManager)
	repos := sqlite.NewRepositories(db)
	fileStorage := localstorage.NewLocalStorage()
	logger := logger.New(os.Stdout, logger.LevelInfo)
	eventbus, err := eventbus.NewGoBroker()
	if err != nil {
		logger.PrintError(err, nil)
	}

	oauthHandler, legacyOAuth := initOAuth(db, coreSession, cfg.OAuth, cfg.OAuth.FrontendCallbackURL)

	return &App{
		User:           initUser(db, coreSession, eventbus),
		Follow:         initFollow(db, eventbus),
		Chat:           initChat(db, hub, repos.UserRepo),
		Comment:        initComment(db, eventbus),
		Topic:          initTopic(db, eventbus),
		Group:          initGroup(db, eventbus),
		Event:          initEvent(db, eventbus),
		OAuth:          oauthHandler,
		LegacyOAuth:    legacyOAuth,
		Hub:            hub,
		Middlware:      mw,
		SessionManager: sessionManager,
		CookieManager:  cookieManager,
		SessionStore:   coreSessionStore,
		Logger:         logger,
		FileStorage:    fileStorage,
	}
}
