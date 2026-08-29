package bootstrap

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"social-network/internal/config"
	"social-network/internal/core/realtime"
	coreserver "social-network/internal/core/server"
	"social-network/internal/pkg/path"
	"social-network/internal/platform/database"
	"social-network/internal/platform/eventbus"
)

// Valid 1x1 image payloads for multi-format upload testing.
var (
	testAuditPNG = []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d,
		0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89, 0x00, 0x00, 0x00,
		0x0a, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00, 0x00, 0x00, 0x00, 0x49,
		0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
	}

	testAuditGIF = []byte{
		0x47, 0x49, 0x46, 0x38, 0x39, 0x61, 0x01, 0x00, 0x01, 0x00, 0x80, 0x00,
		0x00, 0xff, 0xff, 0xff, 0x00, 0x00, 0x00, 0x21, 0xf9, 0x04, 0x01, 0x00,
		0x00, 0x00, 0x00, 0x2c, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00, 0x01, 0x00,
		0x00, 0x02, 0x02, 0x44, 0x01, 0x00, 0x3b,
	}

	testAuditJPEG = []byte{
		0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 0x4a, 0x46, 0x49, 0x46, 0x00, 0x01,
		0x01, 0x01, 0x00, 0x48, 0x00, 0x48, 0x00, 0x00, 0xff, 0xdb, 0x00, 0x43,
		0x00, 0x08, 0x06, 0x06, 0x07, 0x06, 0x05, 0x08, 0x07, 0x07, 0x07, 0x09,
		0x09, 0x08, 0x0a, 0x0c, 0x14, 0x0d, 0x0c, 0x0b, 0x0b, 0x0c, 0x19, 0x12,
		0x13, 0x0f, 0x14, 0x1d, 0x1a, 0x1f, 0x1e, 0x1d, 0x1a, 0x1c, 0x1c, 0x20,
		0x24, 0x2e, 0x27, 0x20, 0x22, 0x2c, 0x23, 0x1c, 0x1c, 0x28, 0x37, 0x29,
		0x2c, 0x30, 0x31, 0x34, 0x34, 0x34, 0x1f, 0x27, 0x39, 0x3d, 0x38, 0x32,
		0x3c, 0x2e, 0x33, 0x34, 0x32, 0xff, 0xc0, 0x00, 0x0b, 0x08, 0x00, 0x01,
		0x00, 0x01, 0x01, 0x01, 0x11, 0x00, 0xff, 0xc4, 0x00, 0x1f, 0x00, 0x00,
		0x01, 0x05, 0x01, 0x01, 0x01, 0x01, 0x01, 0x01, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08,
		0x09, 0x0a, 0x0b, 0xff, 0xda, 0x00, 0x08, 0x01, 0x01, 0x00, 0x00, 0x3f,
		0x00, 0xbf, 0x00, 0xff, 0xd9,
	}
)

type recordedEvent struct {
	Exchange   string
	RoutingKey string
	Body       []byte
	Notif      eventbus.Notification
}

type recordingEventBus struct {
	inner  eventbus.EventBus
	mu     sync.Mutex
	events []recordedEvent
}

func newRecordingEventBus() *recordingEventBus {
	return &recordingEventBus{
		inner: eventbus.NewInMemoryBroker(),
	}
}

func (r *recordingEventBus) Subscribe(ctx context.Context, queue string) (<-chan eventbus.Message, error) {
	return r.inner.Subscribe(ctx, queue)
}

func (r *recordingEventBus) Publish(exchange, routingKey string, body []byte) error {
	r.mu.Lock()
	var notif eventbus.Notification
	_ = json.Unmarshal(body, &notif)
	r.events = append(r.events, recordedEvent{
		Exchange:   exchange,
		RoutingKey: routingKey,
		Body:       body,
		Notif:      notif,
	})
	r.mu.Unlock()
	return r.inner.Publish(exchange, routingKey, body)
}

func (r *recordingEventBus) InitTopology(ctx context.Context) error {
	return r.inner.InitTopology(ctx)
}

func (r *recordingEventBus) Events() []recordedEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	cpy := make([]recordedEvent, len(r.events))
	copy(cpy, r.events)
	return cpy
}

func (r *recordingEventBus) FindEvent(eventType string) *recordedEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.events {
		if e.Notif.Type == eventType {
			return &e
		}
	}
	return nil
}

type auditTestEnv struct {
	db      database.DB
	app     *App
	srv     *coreserver.Server
	httpSrv *httptest.Server
	bus     *recordingEventBus
	api     string
	wsURL   string
	client  *http.Client
}

func setupAuditEnv(t *testing.T) *auditTestEnv {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cfg := &config.ServerConfig{
		Host: "localhost",
		Port: "0",
		Database: config.DatabaseConfig{
			Driver:         "sqlite3",
			Path:           ":memory:",
			Pragma:         "_foreign_keys=on",
			MigrateOnStart: true,
		},
		SessionManager: config.SessionManagerConfig{
			DefaultExpiry:      24 * time.Hour,
			AccessCookieName:   "access_token",
			RefreshCookieName:  "refresh_token",
			CookiePath:         "/",
			SecureCookie:       false,
			HTTPOnlyCookie:     true,
			SameSite:           "Lax",
			MaxSessionsPerUser: 5,
			CleanupInterval:    3600,
			SessionIDLength:    32,
			EnablePersistence:  true,
		},
	}

	db, err := database.NewDB(database.Config{
		Driver: cfg.Database.Driver,
		Path:   cfg.Database.Path,
		Pragma: cfg.Database.Pragma,
	})
	if err != nil {
		t.Fatalf("new db: %v", err)
	}

	resolver := path.NewResolver()
	migrator := database.NewMigrator(db, resolver.GetPath("db/migrations"))
	if err := migrator.Up(ctx); err != nil {
		db.Close()
		t.Fatalf("migrations: %v", err)
	}

	bus := newRecordingEventBus()
	app := Bootstrap(db, cfg, WithEventBus(bus))

	srv := coreserver.New(
		cfg,
		coreserver.WithAuth(app.SessionStore, cfg.SessionManager.AccessCookieName),
		coreserver.WithHandlers(&coreserver.AllHandlers{
			User:    app.User,
			Follow:  app.Follow,
			Chat:    app.Chat,
			Comment: app.Comment,
			Topic:   app.Topic,
			Group:   app.Group,
			Event:   app.Event,
			OAuth:   app.OAuth,
		}),
		coreserver.WithRealtime(app.Realtime.Hub, app.Realtime.Router, []string{"*"}),
	)

	httpSrv := httptest.NewServer(srv.Handler())

	t.Cleanup(func() {
		httpSrv.Close()
		db.Close()
	})

	api := httpSrv.URL + "/api/v1"
	wsURL := "ws" + strings.TrimPrefix(httpSrv.URL, "http") + "/api/v1/ws"

	client := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	return &auditTestEnv{
		db:      db,
		app:     app,
		srv:     srv,
		httpSrv: httpSrv,
		bus:     bus,
		api:     api,
		wsURL:   wsURL,
		client:  client,
	}
}

// User registration helper supporting all required fields and avatar attachments.
func (e *auditTestEnv) registerUser(t *testing.T, email, password, firstName, lastName, nickname, dob, gender, aboutMe string, avatarData []byte, avatarFilename string) (string, int, error) {
	t.Helper()

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fields := map[string]string{
		"email":       email,
		"password":    password,
		"firstName":   firstName,
		"lastName":    lastName,
		"nickname":    nickname,
		"dateOfBirth": dob,
		"gender":      gender,
		"aboutMe":     aboutMe,
	}
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			return "", 0, fmt.Errorf("write field %s: %w", k, err)
		}
	}

	if len(avatarData) > 0 && avatarFilename != "" {
		part, err := w.CreateFormFile("avatar", avatarFilename)
		if err != nil {
			return "", 0, fmt.Errorf("create avatar file: %w", err)
		}
		if _, err := part.Write(avatarData); err != nil {
			return "", 0, fmt.Errorf("write avatar bytes: %w", err)
		}
	}

	if err := w.Close(); err != nil {
		return "", 0, fmt.Errorf("close multipart writer: %w", err)
	}

	resp, err := e.client.Post(e.api+"/register", w.FormDataContentType(), &buf)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return "", resp.StatusCode, fmt.Errorf("register failed with status %d: %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", resp.StatusCode, fmt.Errorf("unmarshal register response: %w", err)
	}

	return result.Data.ID, resp.StatusCode, nil
}

// User login helper returning auth token.
func (e *auditTestEnv) login(t *testing.T, identifier, password string) (string, int, error) {
	t.Helper()

	payload := map[string]string{
		"identifier": identifier,
		"password":   password,
	}
	body, _ := json.Marshal(payload)

	resp, err := e.client.Post(e.api+"/login/email", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", resp.StatusCode, fmt.Errorf("login failed with status %d: %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", resp.StatusCode, fmt.Errorf("unmarshal login response: %w", err)
	}

	token := result.Data.Token
	if token == "" {
		for _, c := range resp.Cookies() {
			if c.Name == "access_token" {
				token = c.Value
				break
			}
		}
	}

	return token, resp.StatusCode, nil
}

func (e *auditTestEnv) getMe(t *testing.T, token string) (map[string]any, int, error) {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, e.api+"/me", nil)
	if token != "" {
		req.AddCookie(&http.Cookie{Name: "access_token", Value: token})
	}

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("getMe status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, resp.StatusCode, err
	}
	return result.Data, resp.StatusCode, nil
}

func (e *auditTestEnv) getProfile(t *testing.T, token, targetUserID string) (map[string]any, int, error) {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, e.api+"/user/profile?user_id="+targetUserID, nil)
	if token != "" {
		req.AddCookie(&http.Cookie{Name: "access_token", Value: token})
	}

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("getProfile status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, resp.StatusCode, err
	}
	return result.Data, resp.StatusCode, nil
}

func (e *auditTestEnv) togglePrivacy(t *testing.T, token string, isPrivate bool) (int, error) {
	t.Helper()

	bodyBytes, _ := json.Marshal(map[string]bool{"isPrivate": isPrivate})
	req, _ := http.NewRequest(http.MethodPost, e.api+"/user/privacy", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, fmt.Errorf("togglePrivacy status %d: %s", resp.StatusCode, string(body))
	}
	return resp.StatusCode, nil
}

func (e *auditTestEnv) connectWS(t *testing.T, token string) *websocket.Conn {
	t.Helper()

	header := http.Header{}
	header.Add("Cookie", "access_token="+token)

	dialer := websocket.Dialer{
		HandshakeTimeout: 5 * time.Second,
	}

	conn, resp, err := dialer.Dial(e.wsURL, header)
	if err != nil {
		t.Fatalf("dial ws (%s): %v", e.wsURL, err)
	}
	if resp != nil {
		_ = resp.Body.Close()
	}
	return conn
}

func sendAuditWSEnvelope(t *testing.T, conn *websocket.Conn, env realtime.Envelope) {
	t.Helper()
	data, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("marshal ws envelope: %v", err)
	}
	if err := conn.WriteMessage(websocket.TextMessage, data); err != nil {
		t.Fatalf("write ws message: %v", err)
	}
}

func readAuditWSMessageOfType(t *testing.T, conn *websocket.Conn, msgType string, timeout time.Duration) realtime.Envelope {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		_ = conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		_, data, err := conn.ReadMessage()
		if err != nil {
			var netErr interface{ Timeout() bool }
			if errors.As(err, &netErr) && netErr.Timeout() {
				continue
			}
			t.Fatalf("read ws message: %v", err)
		}
		var env realtime.Envelope
		if err := json.Unmarshal(data, &env); err != nil {
			continue
		}
		if env.Type == msgType {
			return env
		}
	}
	t.Fatalf("timeout waiting for ws message of type %q", msgType)
	return realtime.Envelope{}
}
