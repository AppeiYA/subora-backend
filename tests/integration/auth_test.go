package integration_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestAuthFlow(t *testing.T) {
	resetState(t)

	// Register.
	name := "Ada Lovelace"
	email := "ada@example.com"
	status, _, resp := sendJSON(t, env.router, http.MethodPost, "/api/v1/auth/register", registerRequest(name, email, testPassword), "")
	if status != http.StatusCreated {
		t.Fatalf("register: status = %d, want 201; message = %q", status, resp.Message)
	}
	if !resp.Success {
		t.Fatalf("register: success = false")
	}
	var user userData
	if err := json.Unmarshal(resp.Data, &user); err != nil {
		t.Fatalf("decode register data: %v", err)
	}
	if user.ID == "" || user.Name != name || user.Email != email {
		t.Fatalf("register data = %+v, want id, name %q, email %q", user, name, email)
	}
	if !strings.HasPrefix(user.ID, "usr-") {
		t.Fatalf("register id = %q, want usr- prefix", user.ID)
	}

	// Login.
	status, _, resp = sendJSON(t, env.router, http.MethodPost, "/api/v1/auth/login", loginRequest(email, testPassword), "")
	if status != http.StatusOK {
		t.Fatalf("login: status = %d, want 200; message = %q", status, resp.Message)
	}
	var tokens tokenData
	if err := json.Unmarshal(resp.Data, &tokens); err != nil {
		t.Fatalf("decode login data: %v", err)
	}
	if tokens.AccessToken == "" || tokens.RefreshToken == "" {
		t.Fatalf("login: expected access and refresh tokens, got %+v", tokens)
	}

	// Me.
	status, _, resp = sendJSON(t, env.router, http.MethodGet, "/api/v1/auth/me", nil, tokens.AccessToken)
	if status != http.StatusOK {
		t.Fatalf("me: status = %d, want 200; message = %q", status, resp.Message)
	}
	var me userData
	if err := json.Unmarshal(resp.Data, &me); err != nil {
		t.Fatalf("decode me data: %v", err)
	}
	if me != user {
		t.Fatalf("me = %+v, want %+v", me, user)
	}

	// Refresh.
	status, _, resp = sendJSON(t, env.router, http.MethodPost, "/api/v1/auth/refresh", map[string]any{"refresh_token": tokens.RefreshToken}, "")
	if status != http.StatusOK {
		t.Fatalf("refresh: status = %d, want 200; message = %q", status, resp.Message)
	}
	var refreshed tokenData
	if err := json.Unmarshal(resp.Data, &refreshed); err != nil {
		t.Fatalf("decode refresh data: %v", err)
	}
	if refreshed.AccessToken == "" || refreshed.RefreshToken == "" {
		t.Fatalf("refresh: expected access and refresh tokens, got %+v", refreshed)
	}
	if refreshed.RefreshToken == tokens.RefreshToken {
		t.Fatal("refresh: expected a new refresh token")
	}

	status, _, resp = sendJSON(t, env.router, http.MethodGet, "/api/v1/auth/me", nil, refreshed.AccessToken)
	if status != http.StatusOK {
		t.Fatalf("me with refreshed access token: status = %d, want 200; message = %q", status, resp.Message)
	}

	// Logout.
	status, _, resp = sendJSON(t, env.router, http.MethodPost, "/api/v1/auth/logout", map[string]any{"refresh_token": refreshed.RefreshToken}, "")
	if status != http.StatusOK {
		t.Fatalf("logout: status = %d, want 200; message = %q", status, resp.Message)
	}
	if !resp.Success {
		t.Fatal("logout: success = false")
	}
}

func TestAuthFailures(t *testing.T) {
	resetState(t)

	mustRegister(t, "Ada Lovelace", "ada@example.com")

	// Duplicate email with different letter case gives 409.
	status, _, resp := sendJSON(t, env.router, http.MethodPost, "/api/v1/auth/register", registerRequest("Another Ada", "ADA@Example.COM", testPassword), "")
	if status != http.StatusConflict {
		t.Fatalf("duplicate register: status = %d, want 409; message = %q", status, resp.Message)
	}
	if resp.Success {
		t.Fatal("duplicate register: success = true, want false")
	}
	if got := countRows(t, `SELECT COUNT(*) FROM users`); got != 1 {
		t.Fatalf("users count after duplicate register = %d, want 1", got)
	}

	// Wrong password gives 401.
	status, _, resp = sendJSON(t, env.router, http.MethodPost, "/api/v1/auth/login", loginRequest("ada@example.com", "WrongPassword1$"), "")
	if status != http.StatusUnauthorized {
		t.Fatalf("login with wrong password: status = %d, want 401; message = %q", status, resp.Message)
	}
	if resp.Success {
		t.Fatal("login with wrong password: success = true, want false")
	}

	// Missing token gives 401.
	status, _, resp = sendJSON(t, env.router, http.MethodGet, "/api/v1/auth/me", nil, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("me without token: status = %d, want 401; message = %q", status, resp.Message)
	}
	if resp.Success {
		t.Fatal("me without token: success = true, want false")
	}
}

func TestRefreshTokenReuseRevokesFamily(t *testing.T) {
	resetState(t)

	tokens := mustRegisterAndLogin(t, "Ada Lovelace", "ada@example.com")

	// First rotation succeeds.
	status, _, resp := sendJSON(t, env.router, http.MethodPost, "/api/v1/auth/refresh", map[string]any{"refresh_token": tokens.RefreshToken}, "")
	if status != http.StatusOK {
		t.Fatalf("first refresh: status = %d, want 200; message = %q", status, resp.Message)
	}
	var second tokenData
	if err := json.Unmarshal(resp.Data, &second); err != nil {
		t.Fatalf("decode first refresh: %v", err)
	}

	// The used token fails.
	status, _, resp = sendJSON(t, env.router, http.MethodPost, "/api/v1/auth/refresh", map[string]any{"refresh_token": tokens.RefreshToken}, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("reuse of used refresh token: status = %d, want 401; message = %q", status, resp.Message)
	}

	// Reuse detection revokes the whole family, so the newest token also fails.
	status, _, resp = sendJSON(t, env.router, http.MethodPost, "/api/v1/auth/refresh", map[string]any{"refresh_token": second.RefreshToken}, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("refresh with newest token after reuse: status = %d, want 401; message = %q", status, resp.Message)
	}

	// A new login starts a fresh family and still works after the old family
	// was revoked.
	fresh := mustLogin(t, "ada@example.com")
	status, _, resp = sendJSON(t, env.router, http.MethodPost, "/api/v1/auth/refresh", map[string]any{"refresh_token": fresh.RefreshToken}, "")
	if status != http.StatusOK {
		t.Fatalf("refresh with new session family: status = %d, want 200; message = %q", status, resp.Message)
	}
}

func TestLogoutRevokesRefreshToken(t *testing.T) {
	resetState(t)

	tokens := mustRegisterAndLogin(t, "Ada Lovelace", "ada@example.com")

	status, _, resp := sendJSON(t, env.router, http.MethodPost, "/api/v1/auth/logout", map[string]any{"refresh_token": tokens.RefreshToken}, "")
	if status != http.StatusOK {
		t.Fatalf("logout: status = %d, want 200; message = %q", status, resp.Message)
	}

	status, _, resp = sendJSON(t, env.router, http.MethodPost, "/api/v1/auth/refresh", map[string]any{"refresh_token": tokens.RefreshToken}, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("refresh after logout: status = %d, want 401; message = %q", status, resp.Message)
	}
}
