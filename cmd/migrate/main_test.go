package main

import (
	"net/url"
	"testing"

	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/config"
)

func TestDatabaseURLFromConfig(t *testing.T) {
	cfg := config.DBConfig{
		Host:        "db.example.test",
		Port:        "5432",
		User:        "db user",
		Password:    "p@ss:/%",
		Name:        "app/db",
		SSLMode:     "verify-full",
		SSLRootCert: "/certs/root cert.pem",
	}

	parsed, err := url.Parse(databaseURLFromConfig(cfg))
	if err != nil {
		t.Fatalf("parse database URL: %v", err)
	}

	if parsed.Scheme != "postgres" {
		t.Errorf("scheme = %q, want postgres", parsed.Scheme)
	}
	if parsed.Host != "db.example.test:5432" {
		t.Errorf("host = %q, want db.example.test:5432", parsed.Host)
	}
	if username := parsed.User.Username(); username != cfg.User {
		t.Errorf("username = %q, want %q", username, cfg.User)
	}
	if password, ok := parsed.User.Password(); !ok || password != cfg.Password {
		t.Errorf("password = %q, present = %t, want configured password", password, ok)
	}
	if parsed.Path != "/"+cfg.Name {
		t.Errorf("path = %q, want %q", parsed.Path, "/"+cfg.Name)
	}

	query := parsed.Query()
	if query.Get("sslmode") != cfg.SSLMode {
		t.Errorf("sslmode = %q, want %q", query.Get("sslmode"), cfg.SSLMode)
	}
	if query.Get("sslrootcert") != cfg.SSLRootCert {
		t.Errorf("sslrootcert = %q, want %q", query.Get("sslrootcert"), cfg.SSLRootCert)
	}
}
