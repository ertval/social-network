package config_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"social-network/internal/config"
)

func TestLoadConfig_Defaults(t *testing.T) {
	cfg, err := config.LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error loading default config: %v", err)
	}

	if cfg.Port != "8080" {
		t.Errorf("expected default Port '8080', got '%s'", cfg.Port)
	}

	if cfg.Host == "" {
		t.Errorf("expected non-empty default Host, got '%s'", cfg.Host)
	}

	if cfg.Database.Driver != "sqlite3" {
		t.Errorf("expected default Database.Driver 'sqlite3', got '%s'", cfg.Database.Driver)
	}

	if cfg.Database.DSN == "" {
		t.Errorf("expected non-empty default Database.DSN")
	}

	if !cfg.Database.MigrateOnStart {
		t.Errorf("expected default Database.MigrateOnStart to be true")
	}

	if !cfg.Database.SeedOnStart {
		t.Errorf("expected default Database.SeedOnStart to be true")
	}

	if cfg.Database.MaxOpenConns != 1 {
		t.Errorf("expected default Database.MaxOpenConns to be 1, got %d", cfg.Database.MaxOpenConns)
	}

	if len(cfg.AllowedOrigins) == 0 {
		t.Errorf("expected non-empty default AllowedOrigins")
	}
}

func TestLoadConfig_Overrides(t *testing.T) {
	t.Setenv("PORT", "9090")
	t.Setenv("HOST", "127.0.0.1")
	t.Setenv("DATABASE_DRIVER", "sqlite3")
	t.Setenv("DATABASE_DSN", "file:custom.db?_journal_mode=WAL&_busy_timeout=5000")
	t.Setenv("DATABASE_MIGRATE_ON_START", "false")
	t.Setenv("DATABASE_SEED_ON_START", "false")
	t.Setenv("DATABASE_MAX_OPEN_CONNS", "5")
	t.Setenv("CORS_ORIGIN", "http://custom.example.com,https://api.example.com")
	t.Setenv("SESSION_SECRET", "supersecret123")
	t.Setenv("REDIS_URL", "redis://localhost:6379")
	t.Setenv("RABBITMQ_URL", "amqp://guest:guest@localhost:5672/")
	t.Setenv("SERVER_READ_TIMEOUT", "12")
	t.Setenv("SERVER_WRITE_TIMEOUT", "24")
	t.Setenv("SERVER_IDLE_TIMEOUT", "36")
	t.Setenv("RATE_LIMIT_ENABLED", "false")
	t.Setenv("RATE_LIMIT_REQUESTS", "200")
	t.Setenv("RATE_LIMIT_WINDOW_SECONDS", "120")
	t.Setenv("RATE_LIMIT_CLEANUP_SECONDS", "180")

	cfg, err := config.LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error loading overridden config: %v", err)
	}

	if cfg.Port != "9090" {
		t.Errorf("expected Port '9090', got '%s'", cfg.Port)
	}
	if cfg.Host != "127.0.0.1" {
		t.Errorf("expected Host '127.0.0.1', got '%s'", cfg.Host)
	}
	if cfg.Database.Driver != "sqlite3" {
		t.Errorf("expected Database.Driver 'sqlite3', got '%s'", cfg.Database.Driver)
	}
	if cfg.Database.DSN != "file:custom.db?_journal_mode=WAL&_busy_timeout=5000" {
		t.Errorf("expected Database.DSN 'file:custom.db?_journal_mode=WAL&_busy_timeout=5000', got '%s'", cfg.Database.DSN)
	}
	if cfg.Database.MigrateOnStart != false {
		t.Errorf("expected Database.MigrateOnStart to be false")
	}
	if cfg.Database.SeedOnStart != false {
		t.Errorf("expected Database.SeedOnStart to be false")
	}
	if cfg.Database.MaxOpenConns != 5 {
		t.Errorf("expected Database.MaxOpenConns to be 5, got %d", cfg.Database.MaxOpenConns)
	}
	expectedOrigins := []string{"http://custom.example.com", "https://api.example.com"}
	if !reflect.DeepEqual(cfg.AllowedOrigins, expectedOrigins) {
		t.Errorf("expected AllowedOrigins %v, got %v", expectedOrigins, cfg.AllowedOrigins)
	}
	if cfg.SessionSecret != "supersecret123" {
		t.Errorf("expected SessionSecret 'supersecret123', got '%s'", cfg.SessionSecret)
	}
	if cfg.RedisURL != "redis://localhost:6379" {
		t.Errorf("expected RedisURL 'redis://localhost:6379', got '%s'", cfg.RedisURL)
	}
	if cfg.RabbitMQURL != "amqp://guest:guest@localhost:5672/" {
		t.Errorf("expected RabbitMQURL 'amqp://guest:guest@localhost:5672/', got '%s'", cfg.RabbitMQURL)
	}
	if cfg.ReadTimeout != 12*time.Second {
		t.Errorf("expected ReadTimeout 12s, got %v", cfg.ReadTimeout)
	}
	if cfg.WriteTimeout != 24*time.Second {
		t.Errorf("expected WriteTimeout 24s, got %v", cfg.WriteTimeout)
	}
	if cfg.IdleTimeout != 36*time.Second {
		t.Errorf("expected IdleTimeout 36s, got %v", cfg.IdleTimeout)
	}
	if cfg.RateLimit.Enabled != false {
		t.Errorf("expected RateLimit.Enabled to be false")
	}
	if cfg.RateLimit.RequestsLimit != 200 {
		t.Errorf("expected RateLimit.RequestsLimit to be 200, got %d", cfg.RateLimit.RequestsLimit)
	}
	if cfg.RateLimit.WindowSeconds != 120 {
		t.Errorf("expected RateLimit.WindowSeconds to be 120, got %d", cfg.RateLimit.WindowSeconds)
	}
	if cfg.RateLimit.Cleanup != 180*time.Second {
		t.Errorf("expected RateLimit.Cleanup to be 180s, got %v", cfg.RateLimit.Cleanup)
	}
}

func TestLoadConfig_LegacyEnvRejection(t *testing.T) {
	legacyVars := []string{
		"SERVER_PORT",
		"SERVER_HOST",
		"CLIENT_HOST",
		"CLIENT_PORT",
		"DB_PATH",
		"DB_DRIVER",
		"DB_PRAGMA",
	}

	for _, v := range legacyVars {
		t.Run(v, func(t *testing.T) {
			t.Setenv(v, "legacy_val")
			_, err := config.LoadConfig()
			if err == nil {
				t.Fatalf("expected error for legacy env var %s, got nil", v)
			}
			if !errors.Is(err, config.ErrLegacyEnvVar) {
				t.Fatalf("expected ErrLegacyEnvVar for %s, got %v", v, err)
			}
		})
	}
}

func TestLoadConfig_PortValidation(t *testing.T) {
	tests := []struct {
		name      string
		portEnv   string
		wantPort  string
		wantErrIs error
	}{
		{
			name:     "standard port",
			portEnv:  "8080",
			wantPort: "8080",
		},
		{
			name:     "port with leading colon",
			portEnv:  ":8080",
			wantPort: "8080",
		},
		{
			name:     "port 3000",
			portEnv:  "3000",
			wantPort: "3000",
		},
		{
			name:     "port 0 allowed",
			portEnv:  "0",
			wantPort: "0",
		},
		{
			name:     "port 65535",
			portEnv:  "65535",
			wantPort: "65535",
		},
		{
			name:      "non-integer port",
			portEnv:   "invalid_port",
			wantErrIs: config.ErrServerPortNotInteger,
		},
		{
			name:      "port with non-digit chars",
			portEnv:   "8080abc",
			wantErrIs: config.ErrServerPortNotInteger,
		},
		{
			name:      "negative port",
			portEnv:   "-1",
			wantErrIs: config.ErrInvalidPort,
		},
		{
			name:      "port out of upper range",
			portEnv:   "65536",
			wantErrIs: config.ErrInvalidPort,
		},
		{
			name:      "large port out of range",
			portEnv:   "70000",
			wantErrIs: config.ErrInvalidPort,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("PORT", tt.portEnv)
			cfg, err := config.LoadConfig()
			if tt.wantErrIs != nil {
				if err == nil {
					t.Fatalf("expected error %v, got nil", tt.wantErrIs)
				}
				if !errors.Is(err, tt.wantErrIs) {
					t.Fatalf("expected error %v, got %v", tt.wantErrIs, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cfg.Port != tt.wantPort {
				t.Errorf("expected Port %q, got %q", tt.wantPort, cfg.Port)
			}
		})
	}
}

func TestLoadConfig_DSN_CORS(t *testing.T) {
	t.Run("custom DSN", func(t *testing.T) {
		t.Setenv("DATABASE_DSN", "file:custom_test.db?_journal_mode=WAL&_busy_timeout=5000")
		cfg, err := config.LoadConfig()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.Database.DSN != "file:custom_test.db?_journal_mode=WAL&_busy_timeout=5000" {
			t.Errorf("expected DSN %q, got %q", "file:custom_test.db?_journal_mode=WAL&_busy_timeout=5000", cfg.Database.DSN)
		}
	})

	t.Run("CORS_ORIGIN comma-separated list", func(t *testing.T) {
		t.Setenv("CORS_ORIGIN", "http://localhost:3000, https://example.com, https://app.example.com")
		cfg, err := config.LoadConfig()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		expected := []string{"http://localhost:3000", "https://example.com", "https://app.example.com"}
		if !reflect.DeepEqual(cfg.AllowedOrigins, expected) {
			t.Errorf("expected AllowedOrigins %v, got %v", expected, cfg.AllowedOrigins)
		}
	})

	t.Run("ALLOWED_ORIGINS fallback when CORS_ORIGIN is empty", func(t *testing.T) {
		t.Setenv("CORS_ORIGIN", "")
		t.Setenv("ALLOWED_ORIGINS", "http://localhost:4000, http://localhost:5000")
		cfg, err := config.LoadConfig()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		expected := []string{"http://localhost:4000", "http://localhost:5000"}
		if !reflect.DeepEqual(cfg.AllowedOrigins, expected) {
			t.Errorf("expected AllowedOrigins %v, got %v", expected, cfg.AllowedOrigins)
		}
	})
}

