package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"social-network/internal/pkg/helpers"
	"social-network/internal/pkg/path"
)

const (
	readTimeout                     = 5
	writeTimeout                    = 10
	idleTimeout                     = 15
	configParts                     = 2
	defaultExpiry                   = 86400
	cleanupInternal                 = 3600
	maxSessionsPerUser              = 5
	sessionIDLenght                 = 32
	userRegisterTimeout             = 15
	refreshTokenExpiry              = 30
	userLoginTimeout                = 15
	defaultRateLimitCleanupSeconds  = 60
	defaultRateLimitWindowSeconds   = 60
	defaultRateLimitRequestCapacity = 100
)

var (
	ErrLegacyEnvVar         = errors.New("legacy environment variable detected")
	ErrMissingServerHost    = errors.New("missing HOST in config")
	ErrServerPortNotInteger = errors.New("invalid PORT: must be integer")
	ErrInvalidPort          = errors.New("invalid PORT: must be between 1 and 65535")
)

var legacyEnvVars = []string{
	"SERVER_PORT",
	"SERVER_HOST",
	"CLIENT_HOST",
	"CLIENT_PORT",
	"DB_PATH",
	"DB_DRIVER",
	"DB_PRAGMA",
}

type ServerConfig struct {
	OAuth          OAuthConfig
	Host           string
	Port           string
	Environment    string
	APIContext     string
	TLSCertFile    string
	TLSKeyFile     string
	Database       DatabaseConfig
	SessionManager SessionManagerConfig
	Timeouts       TimeoutsConfig
	ReadTimeout    time.Duration
	WriteTimeout   time.Duration
	IdleTimeout    time.Duration
	RateLimit      RateLimitConfig
	AllowedOrigins []string
	SessionSecret  string
	RedisURL       string
	RabbitMQURL    string
}

type RateLimitConfig struct {
	Enabled       bool
	RequestsLimit int
	WindowSeconds int64
	Cleanup       time.Duration
}

type OAuthConfig struct {
	FrontendCallbackURL string
	GitHub              GitHubOAuthConfig
	Google              GoogleOAuthConfig
}

type GitHubOAuthConfig struct {
	ClientID            string
	ClientSecret        string
	RedirectURL         string
	FrontendCallbackURL string
	Scopes              []string
}

type GoogleOAuthConfig struct {
	ClientID            string
	ClientSecret        string
	RedirectURL         string
	FrontendCallbackURL string
	TokenURL            string
	Scopes              []string
}

type DatabaseConfig struct {
	Driver         string
	Path           string
	Pragma         string
	DSN            string
	MigrateOnStart bool
	SeedOnStart    bool
	OpenConn       int
	MaxOpenConns   int
}

type SessionManagerConfig struct {
	AccessCookieName   string
	RefreshCookieName  string
	CookiePath         string
	CookieDomain       string
	SameSite           string
	DefaultExpiry      time.Duration
	CleanupInterval    time.Duration
	MaxSessionsPerUser int
	SessionIDLength    int
	SecureCookie       bool
	HTTPOnlyCookie     bool
	EnablePersistence  bool
	LogSessions        bool
	RefreshTokenExpiry time.Duration
}

type TimeoutsConfig struct {
	HandlerTimeouts  HandlerTimeoutsConfig
	UseCasesTimeouts UseCasesTimeoutsConfig
}

type HandlerTimeoutsConfig struct {
	UserRegister time.Duration
	UserLogin    time.Duration
}

type UseCasesTimeoutsConfig struct { // Not implemented yet, but can be used for future use cases
	UserRegister time.Duration
}

func LoadConfig() (*ServerConfig, error) {
	resolver := path.NewResolver()
	envFile, _ := os.ReadFile(resolver.GetPath(".env"))
	envMap := helpers.ParseEnv(string(envFile))

	// Strict rejection of legacy environment variables
	for _, legacyKey := range legacyEnvVars {
		if val, exists := os.LookupEnv(legacyKey); exists && strings.TrimSpace(val) != "" {
			return nil, fmt.Errorf("%w: %s is deprecated, please use standard 12-factor environment variables", ErrLegacyEnvVar, legacyKey)
		}
		if val, exists := envMap[legacyKey]; exists && strings.TrimSpace(val) != "" {
			return nil, fmt.Errorf("%w: %s is deprecated, please use standard 12-factor environment variables", ErrLegacyEnvVar, legacyKey)
		}
	}

	dsn := helpers.GetEnv("DATABASE_DSN", envMap, "db/data/forum.db?_foreign_keys=on&_journal_mode=WAL&_busy_timeout=5000")
	dbPath := dsn
	dbPragma := ""
	if idx := strings.Index(dsn, "?"); idx != -1 {
		dbPath = dsn[:idx]
		dbPragma = dsn[idx+1:]
	}

	maxOpenConns := helpers.GetEnvInt("DATABASE_MAX_OPEN_CONNS", envMap, 1)
	if maxOpenConns <= 0 {
		maxOpenConns = helpers.GetEnvInt("DB_OPEN_CONN", envMap, 1)
	}

	corsOrigin := helpers.GetEnv("CORS_ORIGIN", envMap, "")
	if corsOrigin == "" {
		corsOrigin = helpers.GetEnv("ALLOWED_ORIGINS", envMap, "http://localhost:3001,http://localhost:3000,http://localhost:8080")
	}

	cfg := &ServerConfig{
		Host:           helpers.GetEnv("HOST", envMap, "0.0.0.0"),
		Port:           helpers.GetEnv("PORT", envMap, "8080"),
		Environment:    helpers.GetEnv("ENVIRONMENT", envMap, helpers.GetEnv("SERVER_ENVIRONMENT", envMap, "development")),
		APIContext:     helpers.GetEnv("API_CONTEXT", envMap, helpers.GetEnv("SERVER_API_CONTEXT_V1", envMap, "/api/v1")),
		TLSCertFile:    helpers.GetEnv("TLS_CERT_FILE", envMap, helpers.GetEnv("SERVER_TLS_CERT_FILE", envMap, "")),
		TLSKeyFile:     helpers.GetEnv("TLS_KEY_FILE", envMap, helpers.GetEnv("SERVER_TLS_KEY_FILE", envMap, "")),
		ReadTimeout:    helpers.GetEnvDuration("SERVER_READ_TIMEOUT", envMap, readTimeout),
		WriteTimeout:   helpers.GetEnvDuration("SERVER_WRITE_TIMEOUT", envMap, writeTimeout),
		IdleTimeout:    helpers.GetEnvDuration("SERVER_IDLE_TIMEOUT", envMap, idleTimeout),
		SessionSecret:  helpers.GetEnv("SESSION_SECRET", envMap, ""),
		RedisURL:       helpers.GetEnv("REDIS_URL", envMap, ""),
		RabbitMQURL:    helpers.GetEnv("RABBITMQ_URL", envMap, helpers.GetEnv("NOTIFICATIONS_BROKER_URL", envMap, "")),
		AllowedOrigins: helpers.ParseList(corsOrigin),
		Database: DatabaseConfig{
			Driver:         helpers.GetEnv("DATABASE_DRIVER", envMap, "sqlite3"),
			Path:           dbPath,
			Pragma:         dbPragma,
			DSN:            dsn,
			MigrateOnStart: helpers.GetEnvBool("DATABASE_MIGRATE_ON_START", envMap, true),
			SeedOnStart:    helpers.GetEnvBool("DATABASE_SEED_ON_START", envMap, true),
			OpenConn:       maxOpenConns,
			MaxOpenConns:   maxOpenConns,
		},
		SessionManager: SessionManagerConfig{
			DefaultExpiry:      helpers.GetEnvDuration("SESSION_DEFAULT_EXPIRY", envMap, defaultExpiry),
			SecureCookie:       helpers.GetEnvBool("SESSION_SECURE_COOKIE", envMap, false),
			AccessCookieName:   helpers.GetEnv("SESSION_ACCESS_COOKIE_NAME", envMap, "access_token"),
			RefreshCookieName:  helpers.GetEnv("SESSION_REFRESH_COOKIE_NAME", envMap, "refresh_token"),
			CookiePath:         helpers.GetEnv("SESSION_COOKIE_PATH", envMap, "/"),
			CookieDomain:       helpers.GetEnv("SESSION_COOKIE_DOMAIN", envMap, ""),
			HTTPOnlyCookie:     helpers.GetEnvBool("SESSION_HTTPONLY_COOKIE", envMap, true),
			SameSite:           helpers.GetEnv("SESSION_SAMESITE", envMap, helpers.GetEnv("SESSION_COOKIE_SAME_SITE", envMap, "Lax")),
			CleanupInterval:    helpers.GetEnvDuration("SESSION_CLEANUP_INTERVAL", envMap, cleanupInternal),
			MaxSessionsPerUser: helpers.GetEnvInt("SESSION_MAX_SESSIONS_PER_USER", envMap, maxSessionsPerUser),
			SessionIDLength:    helpers.GetEnvInt("SESSION_ID_LENGTH", envMap, sessionIDLenght),
			EnablePersistence:  helpers.GetEnvBool("SESSION_ENABLE_PERSISTENCE", envMap, true),
			LogSessions:        helpers.GetEnvBool("SESSION_LOG_SESSIONS", envMap, false),
			RefreshTokenExpiry: helpers.GetEnvDuration("SESSION_REFRESH_TOKEN_EXPIRY", envMap, refreshTokenExpiry),
		},
		Timeouts: TimeoutsConfig{
			HandlerTimeouts: HandlerTimeoutsConfig{
				UserRegister: helpers.GetEnvDuration("HANDLER_TIMEOUT_REGISTER", envMap, userRegisterTimeout),
				UserLogin:    helpers.GetEnvDuration("HANDLER_TIMEOUT_LOGIN", envMap, userLoginTimeout),
			},
		},
		OAuth: OAuthConfig{
			GitHub: GitHubOAuthConfig{
				ClientID:            helpers.GetEnv("GITHUB_CLIENT_ID", envMap, ""),
				ClientSecret:        helpers.GetEnv("GITHUB_CLIENT_SECRET", envMap, ""),
				RedirectURL:         helpers.GetEnv("GITHUB_REDIRECT_URL", envMap, "http://localhost:3001/api/v1/auth/oauth/github/callback"),
				Scopes:              helpers.ParseList(helpers.GetEnv("GITHUB_SCOPES", envMap, "user:email")),
				FrontendCallbackURL: helpers.GetEnv("FRONTEND_GITHUB_CALLBACK_URL", envMap, "http://localhost:3001/auth/callback"),
			},
			Google: GoogleOAuthConfig{
				ClientID:            helpers.GetEnv("GOOGLE_CLIENT_ID", envMap, ""),
				ClientSecret:        helpers.GetEnv("GOOGLE_CLIENT_SECRET", envMap, ""),
				RedirectURL:         helpers.GetEnv("GOOGLE_REDIRECT_URL", envMap, "http://localhost:3001/api/v1/auth/oauth/google/callback"),
				Scopes:              helpers.ParseList(helpers.GetEnv("GOOGLE_SCOPES", envMap, "")),
				FrontendCallbackURL: helpers.GetEnv("FRONTEND_GOOGLE_CALLBACK_URL", envMap, "http://localhost:3001/auth/callback"),
				TokenURL:            helpers.GetEnv("GOOGLE_TOKEN_URL", envMap, ""),
			},
			FrontendCallbackURL: helpers.GetEnv("FRONTEND_CALLBACK_URL", envMap, "http://localhost:3001/auth/callback"),
		},
		RateLimit: RateLimitConfig{
			Enabled:       helpers.GetEnvBool("RATE_LIMIT_ENABLED", envMap, true),
			RequestsLimit: helpers.GetEnvInt("RATE_LIMIT_REQUESTS", envMap, defaultRateLimitRequestCapacity),
			WindowSeconds: int64(helpers.GetEnvInt("RATE_LIMIT_WINDOW_SECONDS", envMap, defaultRateLimitWindowSeconds)),
			Cleanup:       helpers.GetEnvDuration("RATE_LIMIT_CLEANUP_SECONDS", envMap, defaultRateLimitCleanupSeconds),
		},
	}

	if cfg.Host == "" {
		return nil, ErrMissingServerHost
	}

	portStr := strings.TrimPrefix(cfg.Port, ":")
	portNum, err := strconv.Atoi(portStr)
	if err != nil {
		return nil, ErrServerPortNotInteger
	}
	if portNum < 0 || portNum > 65535 {
		return nil, ErrInvalidPort
	}
	cfg.Port = portStr

	return cfg, nil
}
