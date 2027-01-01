package vibed

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
)

func TestGetCardFlatAndActivationPendingResponses(t *testing.T) {
	t.Parallel()

	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/cards/card_active":
			if r.Method != http.MethodGet || r.URL.Query().Get("reveal") != "" {
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
			}
			_, _ = io.WriteString(w, `{"id":"card_active","status":"active","last4":"4242","balance_usd":50.25,"frozen":false}`)
		case "/cards/card_frozen":
			_, _ = io.WriteString(w, `{"id":"card_frozen","status":"active","last4":"1111","balance_usd":0,"frozen":true}`)
		case "/cards/card_pending_activation":
			_, _ = io.WriteString(w, `{"id":"card_pending_activation","status":"active","activation_pending":true}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":{"code":"CARD_NOT_FOUND","message":"No such card on your account"}}`)
		}
	}, time.Second)

	ctx := context.Background()
	active, err := client.GetCard(ctx, "card_active")
	if err != nil {
		t.Fatalf("GetCard active: %v", err)
	}
	if active.ProviderCardID != "card_active" || active.Status != "active" || active.Last4 != "4242" || active.BalanceMinor != 5025 || active.Currency != "USD" {
		t.Errorf("active card = %+v", active)
	}

	frozen, err := client.GetCard(ctx, "card_frozen")
	if err != nil || frozen.Status != "frozen" || frozen.Last4 != "1111" {
		t.Fatalf("frozen card = %+v, err = %v", frozen, err)
	}

	pending, err := client.GetCard(ctx, "card_pending_activation")
	if err != nil {
		t.Fatalf("GetCard activation_pending: %v", err)
	}
	if pending.Status != "pending" || pending.Last4 != "" || pending.BalanceMinor != 0 {
		t.Errorf("activation_pending card = %+v, want status pending without last4 or balance", pending)
	}
}

func TestGetCardRejectsInvalidProviderPayloads(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		body         string
		wantIs       error
		wantCode     int
		wantMsgExact string
	}{
		{"empty object", `{}`, cardout.ErrProviderInvalidResponse, http.StatusBadGateway, "invalid card provider response"},
		{"wrapped card envelope", `{"card":{"id":"card_1","status":"active","last4":"4242"}}`, cardout.ErrProviderInvalidResponse, http.StatusBadGateway, "invalid card provider response"},
		{"missing id", `{"status":"active","last4":"4242"}`, cardout.ErrProviderInvalidResponse, http.StatusBadGateway, "invalid card provider response"},
		{"mismatched id", `{"id":"card_other","status":"active","last4":"4242"}`, cardout.ErrProviderInvalidResponse, http.StatusBadGateway, "invalid card provider response"},
		{"missing status", `{"id":"card_1","last4":"4242"}`, cardout.ErrProviderInvalidResponse, http.StatusBadGateway, "invalid card provider response"},
		{"unknown status", `{"id":"card_1","status":"mystery","last4":"4242"}`, cardout.ErrProviderInvalidResponse, http.StatusBadGateway, "invalid card provider response"},
		{"unknown status even when frozen flag set", `{"id":"card_1","status":"mystery","frozen":true}`, cardout.ErrProviderInvalidResponse, http.StatusBadGateway, "invalid card provider response"},
		{"last4 too short", `{"id":"card_1","status":"active","last4":"12"}`, cardout.ErrProviderInvalidResponse, http.StatusBadGateway, "invalid card provider response"},
		{"last4 not digits", `{"id":"card_1","status":"active","last4":"abcd"}`, cardout.ErrProviderInvalidResponse, http.StatusBadGateway, "invalid card provider response"},
		{"balance with too many decimals", `{"id":"card_1","status":"active","last4":"4242","balance_usd":10.123}`, cardout.ErrProviderInvalidResponse, http.StatusBadGateway, "invalid card provider response"},
		{"balance overflows int64 cents", `{"id":"card_1","status":"active","last4":"4242","balance_usd":999999999999999999999999}`, cardout.ErrProviderInvalidResponse, http.StatusBadGateway, "invalid card provider response"},
		{"empty 200 body", ``, cardout.ErrProviderInvalidResponse, http.StatusBadGateway, "invalid card provider response"},
		{"invalid json 200", `{"id":`, cardout.ErrProviderUnavailable, http.StatusServiceUnavailable, "card provider unavailable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, tc.body)
			}, time.Second)

			card, err := client.GetCard(context.Background(), "card_1")
			if card != nil {
				t.Fatalf("expected nil card on invalid response, got %+v", card)
			}
			if !errors.Is(err, tc.wantIs) {
				t.Fatalf("error = %v, want errors.Is %v", err, tc.wantIs)
			}
			customErr := assertCustomError(t, err, tc.wantCode, 0)
			if customErr.Message != tc.wantMsgExact {
				t.Fatalf("message = %q, want exact safe message %q", customErr.Message, tc.wantMsgExact)
			}
		})
	}
}

func TestGetCardEmptyProviderCardIDMakesNoHTTPCalled(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = io.WriteString(w, `{"id":"card_1","status":"active"}`)
	}, time.Second)

	for _, input := range []string{"", "   ", "\t\n"} {
		card, err := client.GetCard(context.Background(), input)
		if err == nil || card != nil {
			t.Fatalf("GetCard(%q) = (%+v, %v), want error", input, card, err)
		}
	}
	if got := calls.Load(); got != 0 {
		t.Fatalf("HTTP calls = %d, want 0 for empty provider card ID", got)
	}
}

func TestGetCardProviderErrorMapping(t *testing.T) {
	t.Parallel()

	const secretHint = "vbd_test_secret_material_pan_4242424242424242_cvv_123"

	cases := []struct {
		name       string
		httpStatus int
		body       string
		header     map[string]string
		wantIs     error
		wantCode   int
		wantRetry  int
	}{
		{
			name: "401 unauthorized", httpStatus: http.StatusUnauthorized,
			body:     `{"error":{"code":"UNAUTHORIZED","message":"` + secretHint + `"}}`,
			wantIs:   cardout.ErrProviderUnavailable,
			wantCode: http.StatusServiceUnavailable,
		},
		{
			name: "403 account paused", httpStatus: http.StatusForbidden,
			body:     `{"error":{"code":"ACCOUNT_PAUSED","message":"` + secretHint + `"}}`,
			wantIs:   cardout.ErrProviderUnavailable,
			wantCode: http.StatusServiceUnavailable,
		},
		{
			name: "404 CARD_NOT_FOUND is card not found", httpStatus: http.StatusNotFound,
			body:     `{"error":{"code":"CARD_NOT_FOUND","message":"No such card on your account"}}`,
			wantIs:   cardout.ErrProviderCardNotFound,
			wantCode: http.StatusNotFound,
		},
		{
			name: "404 empty code is card not found (fake adapter compat)", httpStatus: http.StatusNotFound,
			body:     `{"error":{"code":"","message":"card not found"}}`,
			wantIs:   cardout.ErrProviderCardNotFound,
			wantCode: http.StatusNotFound,
		},
		{
			name: "404 NOT_FOUND is endpoint miss not card miss", httpStatus: http.StatusNotFound,
			body:     `{"error":{"code":"NOT_FOUND","message":"No such endpoint, or no such payment"}}`,
			wantIs:   cardout.ErrProviderUnavailable,
			wantCode: http.StatusServiceUnavailable,
		},
		{
			name: "404 unknown code is not card miss", httpStatus: http.StatusNotFound,
			body:     `{"error":{"code":"SOMETHING_NEW","message":"` + secretHint + `"}}`,
			wantIs:   cardout.ErrProviderUnavailable,
			wantCode: http.StatusServiceUnavailable,
		},
		{
			name: "404 PAYMENT_NOT_FOUND stays payment not found", httpStatus: http.StatusNotFound,
			body:     `{"error":{"code":"PAYMENT_NOT_FOUND","message":"no payment"}}`,
			wantIs:   nil, // checked via status/message below
			wantCode: http.StatusNotFound,
		},
		{
			name: "500 INTERNAL hides provider body", httpStatus: http.StatusInternalServerError,
			body:     `{"error":{"code":"INTERNAL","message":"` + secretHint + `"}}`,
			wantIs:   cardout.ErrProviderUnavailable,
			wantCode: http.StatusServiceUnavailable,
		},
		{
			name: "502 ISSUE_FAILED maps to safe unavailable", httpStatus: http.StatusBadGateway,
			body:     `{"error":{"code":"ISSUE_FAILED","message":"` + secretHint + `"}}`,
			wantIs:   cardout.ErrProviderUnavailable,
			wantCode: http.StatusServiceUnavailable,
		},
		{
			name: "503 PROVIDER_BUSY without retry after", httpStatus: http.StatusServiceUnavailable,
			body:     `{"error":{"code":"PROVIDER_BUSY","message":"busy"}}`,
			wantIs:   cardout.ErrProviderBusy,
			wantCode: http.StatusServiceUnavailable,
		},
		{
			name: "503 PROVIDER_BUSY with retry after", httpStatus: http.StatusServiceUnavailable,
			body:      `{"error":{"code":"PROVIDER_BUSY","message":"busy"}}`,
			header:    map[string]string{"Retry-After": "4"},
			wantIs:    nil,
			wantCode:  http.StatusServiceUnavailable,
			wantRetry: 4,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				for k, v := range tc.header {
					w.Header().Set(k, v)
				}
				w.WriteHeader(tc.httpStatus)
				_, _ = io.WriteString(w, tc.body)
			}, time.Second)

			card, err := client.GetCard(context.Background(), "card_1")
			if err == nil || card != nil {
				t.Fatalf("expected error, got card=%+v err=%v", card, err)
			}
			customErr := assertCustomError(t, err, tc.wantCode, tc.wantRetry)
			if tc.wantIs != nil && !errors.Is(err, tc.wantIs) {
				t.Fatalf("error %v is not %v", err, tc.wantIs)
			}
			if tc.wantIs != nil && tc.wantCode == http.StatusServiceUnavailable && errors.Is(err, cardout.ErrProviderCardNotFound) {
				t.Fatalf("service failure must never be classified as ErrProviderCardNotFound: %v", err)
			}
			if tc.wantCode == http.StatusNotFound && tc.name == "404 PAYMENT_NOT_FOUND stays payment not found" && customErr.Message != "payment not found" {
				t.Fatalf("message = %q, want payment not found", customErr.Message)
			}
			for _, forbidden := range []string{secretHint, "4242424242424242", "cvv", "vbd_test_secret_material"} {
				if strings.Contains(strings.ToLower(customErr.Message), strings.ToLower(forbidden)) {
					t.Fatalf("error message leaks provider secret %q: %q", forbidden, customErr.Message)
				}
			}
		})
	}
}
