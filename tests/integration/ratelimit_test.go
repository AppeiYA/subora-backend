package integration_test

import (
	"net/http"
	"strconv"
	"testing"
	"time"

	app "github.com/AppeiYA/subora-backend/internal"
)

func TestRateLimitReturns429WithRetryAfter(t *testing.T) {
	resetState(t)

	// Build a router with a low login limit for this test only.
	lowLimitCfg := *env.cfg
	lowLimitCfg.RateLimit = env.cfg.RateLimit
	lowLimitCfg.RateLimit.LoginLimit = 2
	lowLimitCfg.RateLimit.LoginWindow = time.Minute

	router, err := app.BuildRouter(&lowLimitCfg, env.suite.Database.DB, env.suite.Redis.Redis)
	if err != nil {
		t.Fatalf("build rate limit router: %v", err)
	}

	// Register through the low-limit router (register limit is 5).
	status, _, resp := sendJSON(t, router, http.MethodPost, "/api/v1/auth/register", registerRequest("Ada Lovelace", "ada@example.com", testPassword), "")
	if status != http.StatusCreated {
		t.Fatalf("register: status = %d, want 201; message = %q", status, resp.Message)
	}

	// Two attempts are allowed. Use a wrong password so each attempt is a 401.
	for i := 0; i < 2; i++ {
		status, _, resp = sendJSON(t, router, http.MethodPost, "/api/v1/auth/login", loginRequest("ada@example.com", "WrongPassword1$"), "")
		if status != http.StatusUnauthorized {
			t.Fatalf("login attempt %d: status = %d, want 401; message = %q", i+1, status, resp.Message)
		}
	}

	// The third attempt exceeds the limit.
	status, header, resp := sendJSON(t, router, http.MethodPost, "/api/v1/auth/login", loginRequest("ada@example.com", testPassword), "")
	if status != http.StatusTooManyRequests {
		t.Fatalf("login over limit: status = %d, want 429; message = %q", status, resp.Message)
	}
	if resp.Success {
		t.Fatal("login over limit: success = true, want false")
	}

	retryAfter := header.Get("Retry-After")
	if retryAfter == "" {
		t.Fatal("login over limit: missing Retry-After header")
	}
	seconds, err := strconv.Atoi(retryAfter)
	if err != nil || seconds < 1 {
		t.Fatalf("Retry-After = %q, want a positive number of seconds", retryAfter)
	}
}
