package config_test

import (
	"os"
	"testing"

	"github.com/avent_erp/internal/config"
)

func TestLoadRejectsWeakProductionSecret(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "dev-secret-change-me")
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("JWT_EXPIRY", "1h")
	// Prevent loading workspace .env from overriding test env for missing keys —
	// godotenv.Load does not override existing env vars.
	_ = os.Setenv("APP_ENV", "production")

	if _, err := config.Load(); err == nil {
		t.Fatal("expected production JWT secret validation error")
	}
}

func TestLoadDevelopmentDefaults(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("JWT_SECRET", "dev-secret-change-me")
	t.Setenv("DATABASE_URL", "postgres://local/test")
	t.Setenv("JWT_EXPIRY", "2h")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.JWTExpiry.Hours() != 2 {
		t.Fatalf("expiry %v", cfg.JWTExpiry)
	}
}
