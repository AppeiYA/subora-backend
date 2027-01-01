package integration_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"

	app "github.com/AppeiYA/subora-backend/internal"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/logger"
)

type cardRowState struct {
	Status string         `db:"status"`
	Last4  sql.NullString `db:"last4"`
}

func readStoredCardRow(t *testing.T, cardID string) cardRowState {
	t.Helper()
	var row cardRowState
	if err := env.suite.Database.DB.Conn().GetContext(
		context.Background(), &row,
		`SELECT status, last4 FROM virtual_cards WHERE id = $1`, cardID,
	); err != nil {
		t.Fatalf("read stored card %s: %v", cardID, err)
	}
	return row
}

func execSQL(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := env.suite.Database.DB.Conn().ExecContext(context.Background(), query, args...); err != nil {
		t.Fatalf("exec SQL %q: %v", query, err)
	}
}

func routerWithVibedBaseURL(t *testing.T, baseURL string) *gin.Engine {
	t.Helper()
	cfg := *env.cfg
	cfg.Vibed = env.cfg.Vibed
	cfg.Vibed.BaseURL = baseURL
	router, err := app.BuildRouter(&cfg, env.suite.Database.DB, env.suite.Redis.Redis)
	if err != nil {
		t.Fatalf("build router for vibed base URL %q: %v", baseURL, err)
	}
	return router
}

func mustCreateTrialSubscription(t *testing.T, token, name string) string {
	t.Helper()
	status, _, resp := sendJSON(
		t, env.router, http.MethodPost, "/api/v1/subscriptions",
		createSubscriptionBody(name, 1999, "USD", "monthly", "2027-06-15", true),
		token,
	)
	if status != http.StatusCreated {
		t.Fatalf("create trial subscription: status = %d, want 201; message = %q", status, resp.Message)
	}
	var sub subscriptionData
	decodeData(t, resp, &sub)
	return sub.ID
}

func assignCardToSubscription(t *testing.T, token, subID, cardID string) {
	t.Helper()
	status, _, resp := sendJSON(
		t, env.router, http.MethodPut, "/api/v1/subscriptions/"+subID+"/card",
		map[string]any{"card_id": cardID}, token,
	)
	if status != http.StatusOK {
		t.Fatalf("assign card %s to subscription %s: status = %d, want 200; message = %q", cardID, subID, status, resp.Message)
	}
	var sub subscriptionData
	decodeData(t, resp, &sub)
	if sub.CardID == nil || *sub.CardID != cardID {
		t.Fatalf("assigned subscription card_id = %v, want %s", sub.CardID, cardID)
	}
}

func TestCardRetrievalSharedGuardAndOrdinaryCards(t *testing.T) {
	resetState(t)

	tokensA := mustRegisterAndLogin(t, "Owner", "guard-owner@example.com")
	tokensB := mustRegisterAndLogin(t, "Other", "guard-other@example.com")

	// One guard card shared by multiple trials/subscriptions, plus one
	// dedicated card attached to a single subscription.
	_, guardCardID := mustCreateFrozenCard(t, env.router, tokensA.AccessToken)
	_, dedicatedCardID := mustCreateFrozenCard(t, env.router, tokensA.AccessToken)

	trials := []string{
		mustCreateTrialSubscription(t, tokensA.AccessToken, "Trial 1"),
		mustCreateTrialSubscription(t, tokensA.AccessToken, "Trial 2"),
		mustCreateSubscription(t, env.router, tokensA.AccessToken),
	}
	for _, subID := range trials {
		assignCardToSubscription(t, tokensA.AccessToken, subID, guardCardID)
	}
	dedicatedSubID := mustCreateSubscription(t, env.router, tokensA.AccessToken)
	assignCardToSubscription(t, tokensA.AccessToken, dedicatedSubID, dedicatedCardID)

	if got := countRows(t, `SELECT COUNT(*) FROM subscriptions WHERE card_id = $1`, guardCardID); got != 3 {
		t.Fatalf("subscriptions referencing guard card = %d, want 3", got)
	}
	if got := countRows(t, `SELECT COUNT(*) FROM virtual_cards WHERE user_id = (SELECT id FROM users WHERE email = $1)`, "guard-owner@example.com"); got != 2 {
		t.Fatalf("guard card sharing created duplicate card rows: count = %d, want 2", got)
	}

	t.Run("owner list returns shared guard card once plus dedicated card", func(t *testing.T) {
		status, _, resp := sendJSON(t, env.router, http.MethodGet, "/api/v1/cards", nil, tokensA.AccessToken)
		if status != http.StatusOK || !resp.Success {
			t.Fatalf("list cards: status = %d, success = %v, msg = %q", status, resp.Success, resp.Message)
		}
		var cards []cardData
		decodeData(t, resp, &cards)
		if len(cards) != 2 {
			t.Fatalf("cards = %+v, want exactly 2 cards (guard once, dedicated once)", cards)
		}
		seen := map[string]cardData{}
		for _, c := range cards {
			seen[c.ID] = c
		}
		g, ok := seen[guardCardID]
		if !ok || g.Status != "frozen" || g.Last4 != "4242" || g.BalanceMinor != 1000 {
			t.Fatalf("guard card in list = %+v (present=%v)", g, ok)
		}
		d, ok := seen[dedicatedCardID]
		if !ok || d.Status != "frozen" || d.Last4 != "4242" || d.BalanceMinor != 1000 {
			t.Fatalf("dedicated card in list = %+v (present=%v)", d, ok)
		}
	})

	t.Run("owner get by ID works for both guard and dedicated cards", func(t *testing.T) {
		for _, id := range []string{guardCardID, dedicatedCardID} {
			status, _, resp := sendJSON(t, env.router, http.MethodGet, "/api/v1/cards/"+id, nil, tokensA.AccessToken)
			if status != http.StatusOK || !resp.Success {
				t.Fatalf("get card %s: status = %d, msg = %q", id, status, resp.Message)
			}
			var card cardData
			decodeData(t, resp, &card)
			if card.ID != id || card.Status != "frozen" || card.Last4 != "4242" {
				t.Fatalf("card %s = %+v", id, card)
			}
		}
	})

	t.Run("state changes on shared guard card stay visible across single card row", func(t *testing.T) {
		status, _, resp := sendJSON(t, env.router, http.MethodPost, "/api/v1/cards/"+guardCardID+"/unfreeze", nil, tokensA.AccessToken)
		if status != http.StatusOK {
			t.Fatalf("unfreeze guard card: status = %d, msg = %q", status, resp.Message)
		}
		status, _, resp = sendJSON(t, env.router, http.MethodGet, "/api/v1/cards/"+guardCardID, nil, tokensA.AccessToken)
		if status != http.StatusOK {
			t.Fatalf("get unfrozen guard card: status = %d", status)
		}
		var card cardData
		decodeData(t, resp, &card)
		if card.Status != "active" {
			t.Fatalf("guard card status after unfreeze = %q, want active", card.Status)
		}
		if got := countRows(t, `SELECT COUNT(*) FROM subscriptions WHERE card_id = $1`, guardCardID); got != 3 {
			t.Fatalf("guard card subscriptions after unfreeze = %d, want 3", got)
		}
	})

	t.Run("another user cannot retrieve guard or dedicated card", func(t *testing.T) {
		for _, id := range []string{guardCardID, dedicatedCardID} {
			status, _, resp := sendJSON(t, env.router, http.MethodGet, "/api/v1/cards/"+id, nil, tokensB.AccessToken)
			if status != http.StatusNotFound || resp.Success || resp.Message != "card not found" {
				t.Fatalf("cross-user get %s: status = %d, msg = %q", id, status, resp.Message)
			}
		}

		status, _, resp := sendJSON(t, env.router, http.MethodGet, "/api/v1/cards", nil, tokensB.AccessToken)
		if status != http.StatusOK || !resp.Success {
			t.Fatalf("other user list: status = %d, msg = %q", status, resp.Message)
		}
		var cards []cardData
		decodeData(t, resp, &cards)
		if cards == nil || len(cards) != 0 {
			t.Fatalf("other user cards = %+v, want non-nil empty slice", cards)
		}
		if string(resp.Data) != "[]" {
			t.Fatalf("other user list data JSON = %s, want []", string(resp.Data))
		}

		// Other user also cannot attach someone else's guard card to their own subscription.
		subB := mustCreateSubscription(t, env.router, tokensB.AccessToken)
		status, _, resp = sendJSON(t, env.router, http.MethodPut, "/api/v1/subscriptions/"+subB+"/card", map[string]any{"card_id": guardCardID}, tokensB.AccessToken)
		if status != http.StatusNotFound {
			t.Fatalf("cross-user assign guard card: status = %d, want 404", status)
		}
	})

	t.Run("nonexistent card returns 404", func(t *testing.T) {
		status, _, resp := sendJSON(t, env.router, http.MethodGet, "/api/v1/cards/vcard-missing", nil, tokensA.AccessToken)
		if status != http.StatusNotFound || resp.Message != "card not found" {
			t.Fatalf("nonexistent card: status = %d, msg = %q", status, resp.Message)
		}
	})
}

func TestCardRetrievalProviderContractOverHTTP(t *testing.T) {
	const (
		secretPAN    = "4242424242424242"
		secretCVV    = "937"
		secretOTP    = "660419"
		secretURL    = "https://vibed.cards/details/one-time-token-xyz"
		secretAPIKey = "vbd_test_leak_canary_key_123456"
		secretUPText = "upstream-secret-payload"
	)
	upstreamBodyWithSecrets := `{"error":{"code":"INTERNAL","message":"` + secretUPText + ` pan=` + secretPAN + ` cvv=` + secretCVV + ` otp=` + secretOTP + ` details_url=` + secretURL + ` key=` + secretAPIKey + `"}}`
	forbiddenInBody := []string{secretPAN, secretCVV, secretOTP, secretURL, secretAPIKey, secretUPText, "one-time-token-xyz", "details_url"}

	cases := []struct {
		name           string
		status         int
		headers        map[string]string
		rawBody        string // if empty, built from payload map
		payload        func(providerID string) any
		wantGetStatus  int
		wantGetMsg     string
		wantCardStatus string // expected in response data on 200
		wantDBStatus   string
		wantDBLast4    string
		wantRetryAfter string
	}{
		{
			name:   "404 NOT_FOUND wrong base URL or missing endpoint never marks card failed",
			status: http.StatusNotFound,
			payload: func(string) any {
				return map[string]any{"error": map[string]any{"code": "NOT_FOUND", "message": "endpoint not found " + secretUPText}}
			},
			wantGetStatus: http.StatusServiceUnavailable,
			wantGetMsg:    "card provider unavailable",
			wantDBStatus:  "frozen",
			wantDBLast4:   "4242",
		},
		{
			name:   "404 unknown error code treated as provider unavailable not missing card",
			status: http.StatusNotFound,
			payload: func(string) any {
				return map[string]any{"error": map[string]any{"code": "ROUTE_NOT_FOUND", "message": "no route"}}
			},
			wantGetStatus: http.StatusServiceUnavailable,
			wantGetMsg:    "card provider unavailable",
			wantDBStatus:  "frozen",
			wantDBLast4:   "4242",
		},
		{
			name:   "404 PAYMENT_NOT_FOUND on card endpoint does not fail card or leak payment text",
			status: http.StatusNotFound,
			payload: func(string) any {
				return map[string]any{"error": map[string]any{"code": "PAYMENT_NOT_FOUND", "message": "payment missing"}}
			},
			wantGetStatus: http.StatusServiceUnavailable,
			wantGetMsg:    "card provider unavailable",
			wantDBStatus:  "frozen",
			wantDBLast4:   "4242",
		},
		{
			name:   "404 CARD_NOT_FOUND marks local card failed and persists it",
			status: http.StatusNotFound,
			payload: func(string) any {
				return map[string]any{"error": map[string]any{"code": "CARD_NOT_FOUND", "message": "card not found at provider"}}
			},
			wantGetStatus:  http.StatusOK,
			wantGetMsg:     "card retrieved",
			wantCardStatus: "failed",
			wantDBStatus:   "failed",
			wantDBLast4:    "4242",
		},
		{
			name:          "500 upstream body with secrets returns sanitized 503",
			status:        http.StatusInternalServerError,
			rawBody:       upstreamBodyWithSecrets,
			wantGetStatus: http.StatusServiceUnavailable,
			wantGetMsg:    "card provider unavailable",
			wantDBStatus:  "frozen",
			wantDBLast4:   "4242",
		},
		{
			name:          "401 upstream unauthorized with secret text returns sanitized 503",
			status:        http.StatusUnauthorized,
			rawBody:       `{"error":{"code":"UNAUTHORIZED","message":"bad key ` + secretAPIKey + ` ` + secretPAN + `"}}`,
			wantGetStatus: http.StatusServiceUnavailable,
			wantGetMsg:    "card provider unavailable",
			wantDBStatus:  "frozen",
			wantDBLast4:   "4242",
		},
		{
			name:          "502 bad gateway returns 503 without upstream text",
			status:        http.StatusBadGateway,
			rawBody:       `{"error":{"code":"BAD_GATEWAY","message":"` + secretUPText + `"}}`,
			wantGetStatus: http.StatusServiceUnavailable,
			wantGetMsg:    "card provider unavailable",
			wantDBStatus:  "frozen",
			wantDBLast4:   "4242",
		},
		{
			name:   "200 empty object does not overwrite frozen status",
			status: http.StatusOK,
			payload: func(string) any {
				return map[string]any{}
			},
			wantGetStatus: http.StatusBadGateway,
			wantGetMsg:    "invalid card provider response",
			wantDBStatus:  "frozen",
			wantDBLast4:   "4242",
		},
		{
			name:          "200 empty body rejected",
			status:        http.StatusOK,
			rawBody:       "",
			payload:       func(string) any { return nil },
			wantGetStatus: http.StatusBadGateway,
			wantGetMsg:    "invalid card provider response",
			wantDBStatus:  "frozen",
			wantDBLast4:   "4242",
		},
		{
			name:   "200 invalid last4 with status change neither mutates nor persists",
			status: http.StatusOK,
			payload: func(id string) any {
				return map[string]any{"id": id, "status": "active", "frozen": false, "last4": "99", "balance_usd": "25.00"}
			},
			wantGetStatus: http.StatusBadGateway,
			wantGetMsg:    "invalid card provider response",
			wantDBStatus:  "frozen",
			wantDBLast4:   "4242",
		},
		{
			name:   "200 non-digit last4 rejected",
			status: http.StatusOK,
			payload: func(id string) any {
				return map[string]any{"id": id, "status": "active", "last4": "abcd"}
			},
			wantGetStatus: http.StatusBadGateway,
			wantGetMsg:    "invalid card provider response",
			wantDBStatus:  "frozen",
			wantDBLast4:   "4242",
		},
		{
			name:   "200 mismatched card id rejected",
			status: http.StatusOK,
			payload: func(string) any {
				return map[string]any{"id": "pp_other_card", "status": "active", "last4": "9999"}
			},
			wantGetStatus: http.StatusBadGateway,
			wantGetMsg:    "invalid card provider response",
			wantDBStatus:  "frozen",
			wantDBLast4:   "4242",
		},
		{
			name:   "200 wrapped card envelope rejected on GET",
			status: http.StatusOK,
			payload: func(id string) any {
				return map[string]any{"card": map[string]any{"id": id, "status": "active", "last4": "4242"}}
			},
			wantGetStatus: http.StatusBadGateway,
			wantGetMsg:    "invalid card provider response",
			wantDBStatus:  "frozen",
			wantDBLast4:   "4242",
		},
		{
			name:   "200 unknown status rejected",
			status: http.StatusOK,
			payload: func(id string) any {
				return map[string]any{"id": id, "status": "exploded", "last4": "4242"}
			},
			wantGetStatus: http.StatusBadGateway,
			wantGetMsg:    "invalid card provider response",
			wantDBStatus:  "frozen",
			wantDBLast4:   "4242",
		},
		{
			name:   "200 invalid balance_usd rejected",
			status: http.StatusOK,
			payload: func(id string) any {
				return map[string]any{"id": id, "status": "frozen", "last4": "4242", "balance_usd": "10.123"}
			},
			wantGetStatus: http.StatusBadGateway,
			wantGetMsg:    "invalid card provider response",
			wantDBStatus:  "frozen",
			wantDBLast4:   "4242",
		},
		{
			name:   "200 activation_pending without last4 or balance is accepted as pending",
			status: http.StatusOK,
			payload: func(id string) any {
				return map[string]any{"id": id, "status": "active", "activation_pending": true}
			},
			wantGetStatus:  http.StatusOK,
			wantGetMsg:     "card retrieved",
			wantCardStatus: "pending",
			wantDBStatus:   "pending",
			wantDBLast4:    "4242",
		},
		{
			name:    "503 with Retry-After propagates header and static message",
			status:  http.StatusServiceUnavailable,
			headers: map[string]string{"Retry-After": "19"},
			payload: func(string) any {
				return map[string]any{"error": map[string]any{"code": "BUSY", "message": secretUPText}}
			},
			wantGetStatus:  http.StatusServiceUnavailable,
			wantGetMsg:     "card provider is busy, try again later",
			wantRetryAfter: "19",
			wantDBStatus:   "frozen",
			wantDBLast4:    "4242",
		},
		{
			name:    "429 with Retry-After propagates header and static message",
			status:  http.StatusTooManyRequests,
			headers: map[string]string{"Retry-After": "8"},
			payload: func(string) any {
				return map[string]any{"error": map[string]any{"code": "RATE_LIMITED", "message": secretUPText}}
			},
			wantGetStatus:  http.StatusTooManyRequests,
			wantGetMsg:     "card provider rate limit reached",
			wantRetryAfter: "8",
			wantDBStatus:   "frozen",
			wantDBLast4:    "4242",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resetState(t)

			// Capture server logs during the requests to prove provider secrets
			// never reach application logs either.
			var logBuf lockedBuffer
			prevLogger := slog.Default()
			slog.SetDefault(slog.New(logger.NewMaskingHandler(slog.NewTextHandler(&logBuf, nil))))
			defer slog.SetDefault(prevLogger)

			tokens := mustRegisterAndLogin(t, "Owner", "contract@example.com")
			_, cardID := mustCreateFrozenCard(t, env.router, tokens.AccessToken)
			providerID := providerCardIDForCard(t, cardID)
			// Seed a known stored last4 so failed/invalid refreshes can be
			// checked for leaving stored last4 completely untouched.
			execSQL(t, `UPDATE virtual_cards SET last4 = '4242' WHERE id = $1`, cardID)
			logBuf.Reset()

			payloadBytes := []byte(tc.rawBody)
			if tc.payload != nil {
				b, err := json.Marshal(tc.payload(providerID))
				if err != nil {
					t.Fatalf("marshal fake provider payload: %v", err)
				}
				payloadBytes = b
			}

			var hits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet && r.URL.Path == "/api/v1/cards/"+providerID {
					hits.Add(1)
					for k, v := range tc.headers {
						w.Header().Set(k, v)
					}
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(tc.status)
					_, _ = w.Write(payloadBytes)
					return
				}
				http.NotFound(w, r)
			}))
			defer srv.Close()

			router := routerWithVibedBaseURL(t, srv.URL+"/api/v1")

			for _, endpoint := range []struct {
				path        string
				isList      bool
				wantDataMsg string
			}{
				{path: "/api/v1/cards/" + cardID, isList: false, wantDataMsg: "card retrieved"},
				{path: "/api/v1/cards", isList: true, wantDataMsg: "cards retrieved"},
			} {
				status, header, raw := sendRawStatusAndBody(t, router, endpoint.path, tokens.AccessToken)
				if status != tc.wantGetStatus {
					t.Fatalf("%s: status = %d, want %d; body = %s", endpoint.path, status, tc.wantGetStatus, raw)
				}
				if header.Get("Retry-After") != tc.wantRetryAfter {
					t.Fatalf("%s: Retry-After = %q, want %q", endpoint.path, header.Get("Retry-After"), tc.wantRetryAfter)
				}

				var resp envelope
				if err := json.Unmarshal([]byte(raw), &resp); err != nil {
					t.Fatalf("%s: decode envelope: %v; raw=%s", endpoint.path, err, raw)
				}
				wantSuccess := tc.wantGetStatus >= 200 && tc.wantGetStatus < 300
				wantMsg := tc.wantGetMsg
				if wantSuccess {
					wantMsg = endpoint.wantDataMsg
				}
				if resp.Success != wantSuccess || resp.Message != wantMsg {
					t.Fatalf("%s: success=%v message=%q, want success=%v message=%q", endpoint.path, resp.Success, resp.Message, wantSuccess, wantMsg)
				}

				for _, secret := range forbiddenInBody {
					if strings.Contains(raw, secret) {
						t.Fatalf("%s: response body leaked %q: %s", endpoint.path, secret, raw)
					}
				}

				if wantSuccess {
					if endpoint.isList {
						var cards []cardData
						decodeData(t, resp, &cards)
						if len(cards) != 1 || cards[0].Status != tc.wantCardStatus {
							t.Fatalf("list cards = %+v, want one card with status %q", cards, tc.wantCardStatus)
						}
					} else {
						var card cardData
						decodeData(t, resp, &card)
						if card.ID != cardID || card.Status != tc.wantCardStatus {
							t.Fatalf("card = %+v, want id %s status %q", card, cardID, tc.wantCardStatus)
						}
						if tc.wantCardStatus == "failed" && card.BalanceMinor != 0 {
							t.Fatalf("failed card balance = %d, want 0", card.BalanceMinor)
						}
					}
				}
			}

			// Once a card is marked failed (or closed), later retrievals serve
			// it from local storage without another provider call.
			wantHits := int32(2)
			if tc.wantDBStatus == "failed" {
				wantHits = 1
			}
			if hits.Load() != wantHits {
				t.Fatalf("provider GET /cards hits = %d, want %d", hits.Load(), wantHits)
			}
			stored := readStoredCardRow(t, cardID)
			if stored.Status != tc.wantDBStatus {
				t.Fatalf("DB status = %q, want %q", stored.Status, tc.wantDBStatus)
			}
			gotLast4 := ""
			if stored.Last4.Valid {
				gotLast4 = stored.Last4.String
			}
			if gotLast4 != tc.wantDBLast4 {
				t.Fatalf("DB last4 = %q, want %q", gotLast4, tc.wantDBLast4)
			}

			logs := logBuf.String()
			for _, secret := range forbiddenInBody {
				if strings.Contains(logs, secret) {
					t.Fatalf("server logs leaked provider secret %q:\n%s", secret, logs)
				}
			}
			if strings.Contains(logs, "panic recovered in http handler") {
				t.Fatalf("handler panicked instead of returning handled response:\n%s", logs)
			}
		})
	}
}

func sendRawStatusAndBody(t *testing.T, router *gin.Engine, path, token string) (int, http.Header, string) {
	t.Helper()
	status, rec := sendRawRequest(t, router, http.MethodGet, path, nil, token)
	return status, rec.Header(), rec.Body.String()
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (b *lockedBuffer) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf.Reset()
}

func TestCardRetrievalMissingStoredProviderCardID(t *testing.T) {
	resetState(t)

	tokens := mustRegisterAndLogin(t, "Owner", "corrupt@example.com")
	_, cardID := mustCreateFrozenCard(t, env.router, tokens.AccessToken)

	// Simulate a corrupt row whose provider_card_id is empty (schema allows ''
	// because the column is only NOT NULL UNIQUE).
	execSQL(t, `UPDATE virtual_cards SET provider_card_id = '' WHERE id = $1`, cardID)

	var providerHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"unexpected","status":"frozen","last4":"4242"}`))
	}))
	defer srv.Close()
	router := routerWithVibedBaseURL(t, srv.URL+"/api/v1")

	for _, path := range []string{"/api/v1/cards/" + cardID, "/api/v1/cards"} {
		status, _, raw := sendRawStatusAndBody(t, router, path, tokens.AccessToken)
		if status != http.StatusInternalServerError {
			t.Fatalf("%s: status = %d, want 500; body=%s", path, status, raw)
		}
		var resp envelope
		if err := json.Unmarshal([]byte(raw), &resp); err != nil {
			t.Fatalf("decode envelope: %v", err)
		}
		if resp.Success || resp.Message != "internal server error" {
			t.Fatalf("%s: envelope = %+v, want generic 500", path, resp)
		}
		if strings.Contains(raw, "provider card id") {
			t.Fatalf("%s: leaked domain validation message (400 text): %s", path, raw)
		}
	}
	if providerHits.Load() != 0 {
		t.Fatalf("provider called %d times for corrupt card without provider id", providerHits.Load())
	}
}

func TestCardRetrievalSchemaDriftReturnsSafe500AndRecovers(t *testing.T) {
	resetState(t)

	tokens := mustRegisterAndLogin(t, "Owner", "drift@example.com")
	_, cardID := mustCreateFrozenCard(t, env.router, tokens.AccessToken)

	execSQL(t, `ALTER TABLE virtual_cards DROP COLUMN last4`)
	restore := func() {
		execSQL(t, `ALTER TABLE virtual_cards ADD COLUMN IF NOT EXISTS last4 VARCHAR(4) NULL`)
	}
	defer func() {
		// Always leave the schema intact for resetState in later tests.
		if _, err := env.suite.Database.DB.Conn().ExecContext(context.Background(), `ALTER TABLE virtual_cards ADD COLUMN IF NOT EXISTS last4 VARCHAR(4) NULL`); err != nil {
			t.Errorf("restore last4 column: %v", err)
		}
	}()

	for _, path := range []string{"/api/v1/cards/" + cardID, "/api/v1/cards"} {
		status, _, raw := sendRawStatusAndBody(t, env.router, path, tokens.AccessToken)
		if status != http.StatusInternalServerError {
			t.Fatalf("schema drift %s: status = %d, want 500; body=%s", path, status, raw)
		}
		var resp envelope
		if err := json.Unmarshal([]byte(raw), &resp); err != nil {
			t.Fatalf("decode envelope: %v", err)
		}
		if resp.Success || resp.Message != "internal server error" {
			t.Fatalf("schema drift %s: envelope = %+v", path, resp)
		}
		for _, leak := range []string{"last4", "column", "virtual_cards", "SQLSTATE", "pq:", "42703", "sql:"} {
			if strings.Contains(raw, leak) {
				t.Fatalf("schema drift %s leaked %q in body: %s", path, leak, raw)
			}
		}
	}

	// Apply the missing column (like applying migration 00004) and verify
	// retrieval immediately recovers and re-syncs last4 from the provider.
	restore()
	status, _, resp := sendJSON(t, env.router, http.MethodGet, "/api/v1/cards/"+cardID, nil, tokens.AccessToken)
	if status != http.StatusOK || !resp.Success {
		t.Fatalf("after restore get card: status = %d, msg = %q", status, resp.Message)
	}
	var card cardData
	decodeData(t, resp, &card)
	if card.Status != "frozen" || card.Last4 != "4242" {
		t.Fatalf("after restore card = %+v, want frozen 4242", card)
	}
}

func TestCardRetrievalDBSyncFailureReturnsSafe500NotFakeState(t *testing.T) {
	resetState(t)

	tokens := mustRegisterAndLogin(t, "Owner", "syncfail@example.com")
	_, cardID := mustCreateFrozenCard(t, env.router, tokens.AccessToken)
	providerID := providerCardIDForCard(t, cardID)

	// Provider-side card becomes active while local row stays frozen, forcing
	// refreshCard to persist a status update.
	if err := env.vibed.Provider().Unfreeze(context.Background(), providerID, "it-unfreeze-"+cardID); err != nil {
		t.Fatalf("unfreeze provider card: %v", err)
	}
	if got := readStoredCardRow(t, cardID).Status; got != "frozen" {
		t.Fatalf("precondition local status = %q, want frozen", got)
	}

	execSQL(t, `
		CREATE OR REPLACE FUNCTION reject_virtual_card_update_for_test() RETURNS trigger AS $$
		BEGIN
			RAISE EXCEPTION 'sync_trigger_secret canary=supersecret_db_password pan=4242424242424242';
		END;
		$$ LANGUAGE plpgsql
	`)
	execSQL(t, `
		CREATE TRIGGER trg_reject_virtual_card_update_for_test
		BEFORE UPDATE ON virtual_cards
		FOR EACH ROW EXECUTE FUNCTION reject_virtual_card_update_for_test()
	`)
	dropTrigger := func() {
		if _, err := env.suite.Database.DB.Conn().ExecContext(context.Background(), `DROP TRIGGER IF EXISTS trg_reject_virtual_card_update_for_test ON virtual_cards`); err != nil {
			t.Errorf("drop trigger: %v", err)
		}
		if _, err := env.suite.Database.DB.Conn().ExecContext(context.Background(), `DROP FUNCTION IF EXISTS reject_virtual_card_update_for_test()`); err != nil {
			t.Errorf("drop trigger function: %v", err)
		}
	}
	defer dropTrigger()

	t.Run("refresh status write failure returns 500 generic and leaves DB frozen", func(t *testing.T) {
		for _, path := range []string{"/api/v1/cards/" + cardID, "/api/v1/cards"} {
			status, _, raw := sendRawStatusAndBody(t, env.router, path, tokens.AccessToken)
			if status != http.StatusInternalServerError {
				t.Fatalf("%s: status = %d, want 500; body=%s", path, status, raw)
			}
			var resp envelope
			if err := json.Unmarshal([]byte(raw), &resp); err != nil {
				t.Fatalf("decode envelope: %v", err)
			}
			if resp.Success || resp.Message != "internal server error" {
				t.Fatalf("%s: envelope = %+v", path, resp)
			}
			for _, leak := range []string{"sync_trigger_secret", "supersecret_db_password", "4242424242424242", "trigger", "plpgsql", "RAISE"} {
				if strings.Contains(raw, leak) {
					t.Fatalf("%s leaked %q in body: %s", path, leak, raw)
				}
			}
			if got := readStoredCardRow(t, cardID).Status; got != "frozen" {
				t.Fatalf("DB status after failed update = %q, want frozen", got)
			}
		}
	})

	t.Run("fail-marking write failure returns 500 instead of unpersisted 200 failed", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":"CARD_NOT_FOUND","message":"gone"}}`))
		}))
		defer srv.Close()
		router := routerWithVibedBaseURL(t, srv.URL+"/api/v1")

		for _, path := range []string{"/api/v1/cards/" + cardID, "/api/v1/cards"} {
			status, _, raw := sendRawStatusAndBody(t, router, path, tokens.AccessToken)
			if status != http.StatusInternalServerError {
				t.Fatalf("%s: status = %d, want 500 (not 200 failed); body=%s", path, status, raw)
			}
			var resp envelope
			if err := json.Unmarshal([]byte(raw), &resp); err != nil {
				t.Fatalf("decode envelope: %v", err)
			}
			if resp.Success || resp.Message != "internal server error" {
				t.Fatalf("%s: envelope = %+v", path, resp)
			}
			if strings.Contains(raw, "sync_trigger_secret") {
				t.Fatalf("%s leaked trigger text: %s", path, raw)
			}
			if got := readStoredCardRow(t, cardID).Status; got != "frozen" {
				t.Fatalf("DB status after failed fail-mark = %q, want frozen (unpersisted failed must not be reported)", got)
			}
		}
	})

	// Removing the failing trigger restores normal live sync.
	dropTrigger()
	status, _, resp := sendJSON(t, env.router, http.MethodGet, "/api/v1/cards/"+cardID, nil, tokens.AccessToken)
	if status != http.StatusOK {
		t.Fatalf("after dropping trigger: status = %d, msg = %q", status, resp.Message)
	}
	var card cardData
	decodeData(t, resp, &card)
	if card.Status != "active" || readStoredCardRow(t, cardID).Status != "active" {
		t.Fatalf("after dropping trigger card status = %q (db %q), want active", card.Status, readStoredCardRow(t, cardID).Status)
	}
}
