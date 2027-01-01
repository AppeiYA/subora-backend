package config

import (
	"os"
	"testing"
)

func clearEnv(t *testing.T, key string) {
	t.Helper()
	t.Setenv(key, "")
	if err := os.Unsetenv(key); err != nil {
		t.Fatalf("unset %s: %v", key, err)
	}
}

func TestLoadServerConfig_Address(t *testing.T) {
	t.Run("defaults to :8000 when both are unset", func(t *testing.T) {
		clearEnv(t, "SERVER_PORT")
		clearEnv(t, "PORT")

		cfg, err := LoadServerConfig()
		if err != nil {
			t.Fatalf("LoadServerConfig: %v", err)
		}
		if cfg.Address != ":8000" {
			t.Fatalf("Address = %q, want :8000", cfg.Address)
		}
	})

	t.Run("uses :PORT when SERVER_PORT is unset", func(t *testing.T) {
		clearEnv(t, "SERVER_PORT")
		t.Setenv("PORT", "3000")

		cfg, err := LoadServerConfig()
		if err != nil {
			t.Fatalf("LoadServerConfig: %v", err)
		}
		if cfg.Address != ":3000" {
			t.Fatalf("Address = %q, want :3000", cfg.Address)
		}
	})

	t.Run("SERVER_PORT wins over PORT", func(t *testing.T) {
		t.Setenv("SERVER_PORT", ":9090")
		t.Setenv("PORT", "3000")

		cfg, err := LoadServerConfig()
		if err != nil {
			t.Fatalf("LoadServerConfig: %v", err)
		}
		if cfg.Address != ":9090" {
			t.Fatalf("Address = %q, want :9090", cfg.Address)
		}
	})

	t.Run("prefixes a port-only SERVER_PORT", func(t *testing.T) {
		t.Setenv("SERVER_PORT", "8000")
		clearEnv(t, "PORT")

		cfg, err := LoadServerConfig()
		if err != nil {
			t.Fatalf("LoadServerConfig: %v", err)
		}
		if cfg.Address != ":8000" {
			t.Fatalf("Address = %q, want :8000", cfg.Address)
		}
	})
}

func TestLoadFrontendConfig_DefaultBaseURL(t *testing.T) {
	clearEnv(t, "FRONTEND_BASE_URL")

	cfg, err := LoadFrontendConfig()
	if err != nil {
		t.Fatalf("LoadFrontendConfig: %v", err)
	}
	if cfg.BaseURL != "http://localhost:5173" {
		t.Fatalf("BaseURL = %q, want http://localhost:5173", cfg.BaseURL)
	}
}
