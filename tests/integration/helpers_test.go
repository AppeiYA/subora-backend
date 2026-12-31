package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

type envelope struct {
	Success bool            `json:"success"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
	Error   string          `json:"error"`
	Details []fieldError    `json:"details"`
}

type fieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type userData struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type tokenData struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

type subscriptionData struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	AmountMinor     int64   `json:"amount_minor"`
	Currency        string  `json:"currency"`
	BillingCycle    string  `json:"billing_cycle"`
	NextBillingDate string  `json:"next_billing_date"`
	IsTrial         bool    `json:"is_trial"`
	Status          string  `json:"status"`
	CardID          *string `json:"card_id"`
	CreatedAt       string  `json:"created_at"`
}

const testPassword = "Password123$"

func sendJSON(
	t *testing.T,
	router *gin.Engine,
	method, path string,
	body any,
	accessToken string,
) (int, http.Header, envelope) {
	t.Helper()

	var reader *bytes.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request body: %v", err)
		}
		reader = bytes.NewReader(payload)
	} else {
		reader = bytes.NewReader(nil)
	}

	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+accessToken)
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	var resp envelope
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode response %s %s (status %d): %v; body: %s", method, path, rec.Code, err, rec.Body.String())
		}
	}

	return rec.Code, rec.Header(), resp
}

func registerRequest(name, email, password string) map[string]any {
	return map[string]any{
		"name":     name,
		"email":    email,
		"password": password,
	}
}

func loginRequest(email, password string) map[string]any {
	return map[string]any{
		"email":    email,
		"password": password,
	}
}

func mustRegister(t *testing.T, name, email string) userData {
	t.Helper()

	status, _, resp := sendJSON(t, env.router, http.MethodPost, "/api/v1/auth/register", registerRequest(name, email, testPassword), "")
	if status != http.StatusCreated {
		t.Fatalf("register %s: status = %d, want 201; message = %q", email, status, resp.Message)
	}
	if !resp.Success {
		t.Fatalf("register %s: success = false", email)
	}

	var user userData
	if err := json.Unmarshal(resp.Data, &user); err != nil {
		t.Fatalf("decode registered user: %v", err)
	}
	return user
}

func mustLogin(t *testing.T, email string) tokenData {
	t.Helper()

	status, _, resp := sendJSON(t, env.router, http.MethodPost, "/api/v1/auth/login", loginRequest(email, testPassword), "")
	if status != http.StatusOK {
		t.Fatalf("login %s: status = %d, want 200; message = %q", email, status, resp.Message)
	}
	if !resp.Success {
		t.Fatalf("login %s: success = false", email)
	}

	var tokens tokenData
	if err := json.Unmarshal(resp.Data, &tokens); err != nil {
		t.Fatalf("decode tokens: %v", err)
	}
	if tokens.AccessToken == "" || tokens.RefreshToken == "" {
		t.Fatalf("login %s: expected both tokens, got %+v", email, tokens)
	}
	return tokens
}

// mustRegisterAndLogin creates a user and returns its tokens.
func mustRegisterAndLogin(t *testing.T, name, email string) tokenData {
	t.Helper()
	mustRegister(t, name, email)
	return mustLogin(t, email)
}

func createSubscriptionBody(name string, amountMinor int64, currency, cycle, nextBillingDate string, isTrial bool) map[string]any {
	return map[string]any{
		"name":              name,
		"amount_minor":      amountMinor,
		"currency":          currency,
		"billing_cycle":     cycle,
		"next_billing_date": nextBillingDate,
		"is_trial":          isTrial,
	}
}

func countRows(t *testing.T, query string, args ...any) int {
	t.Helper()

	var count int
	if err := env.suite.Database.DB.Conn().GetContext(context.Background(), &count, query, args...); err != nil {
		t.Fatalf("count query %q: %v", query, err)
	}
	return count
}
