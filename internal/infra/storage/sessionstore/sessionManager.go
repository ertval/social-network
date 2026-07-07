package sessionstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"social-network/internal/config"
	"social-network/internal/domain/session"
	"social-network/internal/domain/user"
	"social-network/internal/pkg/uuid"
)

const (
	contextTimeout = 15 * time.Second
)

type CreateSessionRequest struct {
	UserID    string
	IPAddress string
	Token     string
}

type Manager struct {
	db             *sql.DB
	tokenGenerator tokenGenerator
	sessionConfig  config.SessionManagerConfig
}

func NewSessionManager(db *sql.DB, sessionConfig config.SessionManagerConfig) session.Manager {
	return &Manager{
		db:             db,
		sessionConfig:  sessionConfig,
		tokenGenerator: uuid.NewProvider(),
	}
}

type tokenGenerator interface {
	NewUUID() string
}

func (sm *Manager) CreateSession(ctx context.Context, userID string) (*session.Session, error) {
	query := `
	INSERT INTO sessions (token, user_id, expires_at, refresh_token, refresh_token_expires_at)
	VALUES (?, ?, ?, ?, ?)`

	stmt, err := sm.db.PrepareContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("prepare failed: %w", err)
	}
	defer stmt.Close()

	newSessionToken := sm.tokenGenerator.NewUUID()
	newrefreshToken := sm.tokenGenerator.NewUUID()

	expiry := time.Now().UTC().Add(sm.sessionConfig.DefaultExpiry)
	refreshExpiry := expiry.Add(sm.sessionConfig.RefreshTokenExpiry)

	_, err = stmt.ExecContext(
		ctx,
		newSessionToken,
		userID,
		expiry,

		newrefreshToken,
		refreshExpiry,
	)
	if err != nil {
		return nil, err
	}

	err = sm.DeleteSessionWhenNewCreated(ctx, newSessionToken, userID)
	if err != nil {
		return nil, err
	}

	session := &session.Session{
		AccessToken:        newSessionToken,
		UserID:             userID,
		Expiry:             expiry,
		RefreshToken:       newrefreshToken,
		RefreshTokenExpiry: refreshExpiry,
	}

	return session, nil
}

func (sm *Manager) GetSession(sessionID string) (*session.Session, error) {
	ctx, cancel := context.WithTimeout(context.Background(), contextTimeout)
	defer cancel()

	query := `SELECT token, user_id, expires_at FROM sessions WHERE token = ?`

	stmt, err := sm.db.PrepareContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("prepare failed: %w", err)
	}
	defer stmt.Close()

	row := stmt.QueryRowContext(ctx, sessionID)

	var session session.Session

	err = row.Scan(&session.AccessToken, &session.UserID, &session.Expiry)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrSessionNotFound
		}
		return nil, err
	}

	if session.Expiry.Before(time.Now()) {
		_ = sm.DeleteSession(sessionID)
		return nil, ErrSessionExpired
	}
	return &session, nil
}

func (sm *Manager) GetSessionFromSessionTokens(sessionToken, refreshToken string) (*session.Session, error) {
	ctx, cancel := context.WithTimeout(context.Background(), contextTimeout)
	defer cancel()

	query := `
	SELECT token, user_id, expires_at, refresh_token, refresh_token_expires_at
	FROM sessions
	WHERE token = ? AND refresh_token = ?`

	stmt, err := sm.db.PrepareContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("prepare failed: %w", err)
	}
	defer stmt.Close()

	row := stmt.QueryRowContext(ctx, sessionToken, refreshToken)

	var session session.Session

	err = row.Scan(&session.AccessToken, &session.UserID, &session.Expiry,
		&session.RefreshToken, &session.RefreshTokenExpiry)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrSessionNotFound
		}
		return nil, err
	}

	return &session, nil
}

func (sm *Manager) GetSessionByRefreshToken(refreshToken string) (*session.Session, error) {
	ctx, cancel := context.WithTimeout(context.Background(), contextTimeout)
	defer cancel()

	query := `
	SELECT token, user_id, expires_at, refresh_token, refresh_token_expires_at
	FROM sessions
	WHERE refresh_token = ?`

	stmt, err := sm.db.PrepareContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("prepare failed: %w", err)
	}
	defer stmt.Close()

	row := stmt.QueryRowContext(ctx, refreshToken)

	var session session.Session

	err = row.Scan(&session.AccessToken, &session.UserID, &session.Expiry,
		&session.RefreshToken, &session.RefreshTokenExpiry)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrSessionNotFound
		}
		return nil, err
	}

	return &session, nil
}

func (sm *Manager) GetUserFromSession(sessionID string) (*user.User, error) {
	ctx, cancel := context.WithTimeout(context.Background(), contextTimeout)
	defer cancel()

	query := `
    SELECT 
        u.id,
        u.email,
        u.username,
		u.first_name,
		u.last_name,
        u.created_at,
		u.updated_at,
        u.avatar_url,
        u.password_hash
    FROM users u
    INNER JOIN sessions s ON s.user_id = u.id
    WHERE s.token = ?
	`

	stmt, err := sm.db.PrepareContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("prepare failed: %w", err)
	}
	defer stmt.Close()

	row := stmt.QueryRowContext(ctx, sessionID)

	var User user.User

	err = row.Scan(
		&User.ID,
		&User.Email,
		&User.Nickname,
		&User.FirstName,
		&User.LastName,
		&User.CreatedAt,
		&User.UpdatedAt,
		&User.AvatarURL,
		&User.Password,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	return &User, nil
}

func (sm *Manager) DeleteSession(sessionID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), contextTimeout)
	defer cancel()

	query := `DELETE FROM sessions WHERE token = ?`

	stmt, err := sm.db.PrepareContext(ctx, query)
	if err != nil {
		return fmt.Errorf("prepare failed: %w", err)
	}
	defer stmt.Close()

	_, err = stmt.ExecContext(ctx, sessionID)
	return err
}

func (sm *Manager) DeleteSessionWhenNewCreated(ctx context.Context, sessionID string, userID string) error {
	query := `DELETE FROM sessions WHERE user_id = ? AND token != ?`

	stmt, err := sm.db.PrepareContext(ctx, query)
	if err != nil {
		return fmt.Errorf("prepare failed: %w", err)
	}
	defer stmt.Close()

	_, err = stmt.ExecContext(ctx, userID, sessionID)
	return err
}

func (sm *Manager) ValidateSession(sessionID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), contextTimeout)
	defer cancel()

	query := `
        SELECT expires_at 
        FROM sessions 
        WHERE token = ?
    `

	stmt, err := sm.db.PrepareContext(ctx, query)
	if err != nil {
		return fmt.Errorf("prepare failed: %w", err)
	}
	defer stmt.Close()

	var expiresAt time.Time
	err = stmt.QueryRowContext(ctx, sessionID).Scan(&expiresAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrSessionNotFound
		}
		return fmt.Errorf("scanning session failed: %w", err)
	}

	if expiresAt.Before(time.Now()) {
		_ = sm.DeleteSession(sessionID)
		return ErrSessionExpired
	}

	return nil
}
