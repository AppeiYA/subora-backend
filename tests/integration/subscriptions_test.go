package integration_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestSubscriptionsRoundTripAndOrder(t *testing.T) {
	resetState(t)

	tokens := mustRegisterAndLogin(t, "Ada Lovelace", "ada@example.com")

	firstBody := createSubscriptionBody("Streaming Plan", 1999, "USD", "monthly", "2027-01-15", true)
	status, _, resp := sendJSON(t, env.router, http.MethodPost, "/api/v1/subscriptions", firstBody, tokens.AccessToken)
	if status != http.StatusCreated {
		t.Fatalf("create first subscription: status = %d, want 201; message = %q", status, resp.Message)
	}
	var first subscriptionData
	if err := json.Unmarshal(resp.Data, &first); err != nil {
		t.Fatalf("decode first subscription: %v", err)
	}

	if !strings.HasPrefix(first.ID, "sub-") {
		t.Fatalf("subscription id = %q, want sub- prefix", first.ID)
	}
	if first.Name != "Streaming Plan" || first.AmountMinor != 1999 || first.Currency != "USD" ||
		first.BillingCycle != "monthly" || first.NextBillingDate != "2027-01-15" || !first.IsTrial {
		t.Fatalf("first subscription fields did not round-trip: %+v", first)
	}
	if first.Status != "active" {
		t.Fatalf("first subscription status = %q, want active", first.Status)
	}
	createdAt, err := time.Parse(time.RFC3339, first.CreatedAt)
	if err != nil {
		t.Fatalf("first subscription created_at = %q, want RFC 3339: %v", first.CreatedAt, err)
	}

	// Make sure the second row has a later created_at.
	time.Sleep(10 * time.Millisecond)

	secondBody := createSubscriptionBody("Annual Tool", 12000, "USD", "yearly", "2028-02-29", false)
	status, _, resp = sendJSON(t, env.router, http.MethodPost, "/api/v1/subscriptions", secondBody, tokens.AccessToken)
	if status != http.StatusCreated {
		t.Fatalf("create second subscription: status = %d, want 201; message = %q", status, resp.Message)
	}
	var second subscriptionData
	if err := json.Unmarshal(resp.Data, &second); err != nil {
		t.Fatalf("decode second subscription: %v", err)
	}
	if second.Name != "Annual Tool" || second.AmountMinor != 12000 || second.Currency != "USD" ||
		second.BillingCycle != "yearly" || second.NextBillingDate != "2028-02-29" || second.IsTrial {
		t.Fatalf("second subscription fields did not round-trip: %+v", second)
	}
	if second.Status != "active" {
		t.Fatalf("second subscription status = %q, want active", second.Status)
	}
	secondCreatedAt, err := time.Parse(time.RFC3339, second.CreatedAt)
	if err != nil {
		t.Fatalf("second subscription created_at = %q, want RFC 3339: %v", second.CreatedAt, err)
	}
	if !secondCreatedAt.After(createdAt) {
		t.Fatalf("second created_at %v should be after first created_at %v", secondCreatedAt, createdAt)
	}

	// List returns both, newest first.
	status, _, resp = sendJSON(t, env.router, http.MethodGet, "/api/v1/subscriptions", nil, tokens.AccessToken)
	if status != http.StatusOK {
		t.Fatalf("list subscriptions: status = %d, want 200; message = %q", status, resp.Message)
	}
	var list []subscriptionData
	if err := json.Unmarshal(resp.Data, &list); err != nil {
		t.Fatalf("decode subscription list: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("subscription list length = %d, want 2", len(list))
	}
	if list[0].ID != second.ID || list[1].ID != first.ID {
		t.Fatalf("subscription order = [%q, %q], want newest first [%q, %q]", list[0].ID, list[1].ID, second.ID, first.ID)
	}
}

func TestSubscriptionIsolationBetweenUsers(t *testing.T) {
	resetState(t)

	tokensA := mustRegisterAndLogin(t, "User A", "user-a@example.com")
	tokensB := mustRegisterAndLogin(t, "User B", "user-b@example.com")

	status, _, resp := sendJSON(
		t,
		env.router,
		http.MethodPost,
		"/api/v1/subscriptions",
		createSubscriptionBody("A Only", 999, "USD", "monthly", "2027-03-01", false),
		tokensA.AccessToken,
	)
	if status != http.StatusCreated {
		t.Fatalf("user A create subscription: status = %d, want 201; message = %q", status, resp.Message)
	}

	// User B sees an empty list.
	status, _, resp = sendJSON(t, env.router, http.MethodGet, "/api/v1/subscriptions", nil, tokensB.AccessToken)
	if status != http.StatusOK {
		t.Fatalf("user B list subscriptions: status = %d, want 200; message = %q", status, resp.Message)
	}
	var listB []subscriptionData
	if err := json.Unmarshal(resp.Data, &listB); err != nil {
		t.Fatalf("decode user B subscription list: %v", err)
	}
	if len(listB) != 0 {
		t.Fatalf("user B sees %d subscriptions, want 0", len(listB))
	}

	// User A still sees its own subscription.
	status, _, resp = sendJSON(t, env.router, http.MethodGet, "/api/v1/subscriptions", nil, tokensA.AccessToken)
	if status != http.StatusOK {
		t.Fatalf("user A list subscriptions: status = %d, want 200; message = %q", status, resp.Message)
	}
	var listA []subscriptionData
	if err := json.Unmarshal(resp.Data, &listA); err != nil {
		t.Fatalf("decode user A subscription list: %v", err)
	}
	if len(listA) != 1 || listA[0].Name != "A Only" {
		t.Fatalf("user A subscriptions = %+v, want one subscription named A Only", listA)
	}
}

func TestSubscriptionValidation(t *testing.T) {
	resetState(t)

	tokens := mustRegisterAndLogin(t, "Ada Lovelace", "ada@example.com")
	token := tokens.AccessToken

	cases := []struct {
		name string
		body map[string]any
	}{
		{"zero amount", createSubscriptionBody("Plan", 0, "USD", "monthly", "2027-01-15", false)},
		{"negative amount", createSubscriptionBody("Plan", -100, "USD", "monthly", "2027-01-15", false)},
		{"bad currency", createSubscriptionBody("Plan", 1999, "NGN", "monthly", "2027-01-15", false)},
		{"bad billing cycle", createSubscriptionBody("Plan", 1999, "USD", "weekly", "2027-01-15", false)},
		{"bad date format", createSubscriptionBody("Plan", 1999, "USD", "monthly", "15-01-2027", false)},
		{"impossible date", createSubscriptionBody("Plan", 1999, "USD", "monthly", "2026-02-30", false)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, _, resp := sendJSON(t, env.router, http.MethodPost, "/api/v1/subscriptions", tc.body, token)
			if status != http.StatusBadRequest {
				t.Fatalf("%s: status = %d, want 400; message = %q", tc.name, status, resp.Message)
			}
			if resp.Success {
				t.Fatalf("%s: success = true, want false", tc.name)
			}
		})
	}

	if got := countRows(t, `SELECT COUNT(*) FROM subscriptions`); got != 0 {
		t.Fatalf("subscriptions saved after validation failures = %d, want 0", got)
	}

	status, _, resp := sendJSON(t, env.router, http.MethodGet, "/api/v1/subscriptions", nil, token)
	if status != http.StatusOK {
		t.Fatalf("list after validation failures: status = %d, want 200; message = %q", status, resp.Message)
	}
	var list []subscriptionData
	if err := json.Unmarshal(resp.Data, &list); err != nil {
		t.Fatalf("decode subscription list: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("subscription list after validation failures = %d items, want 0", len(list))
	}
}
