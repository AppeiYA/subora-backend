package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// paymentProxy wraps the shared fakeVibed HTTP server so tests can inject
// malformed or failing Vibed responses over real HTTP and record retry headers.
type paymentProxy struct {
	mu sync.Mutex

	proxy *httputil.ReverseProxy

	createPaymentMode string // "", "empty_object", "bad_json"
	getCardFailures   int    // fail this many plain GET /cards/{id} requests with a secret 500

	createPaymentHits  int
	freezeHits         int
	getCardHits        int
	createIdempotencyK []string
}

func newPaymentProxy() (*paymentProxy, *httptest.Server) {
	target, _ := url.Parse(env.vibed.server.URL)
	p := &paymentProxy{proxy: httputil.NewSingleHostReverseProxy(target)}
	srv := httptest.NewServer(p)
	return p, srv
}

func (p *paymentProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path

	p.mu.Lock()
	switch {
	case r.Method == http.MethodPost && path == "/api/v1/payments":
		p.createPaymentHits++
		p.createIdempotencyK = append(p.createIdempotencyK, r.Header.Get("Idempotency-Key"))
		mode := p.createPaymentMode
		p.mu.Unlock()
		if mode != "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			if mode == "empty_object" {
				_, _ = w.Write([]byte(`{}`))
			} else {
				_, _ = w.Write([]byte(`{"id":`))
			}
			return
		}
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/cards/") && strings.HasSuffix(path, "/freeze"):
		p.freezeHits++
		p.mu.Unlock()
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/cards/") &&
		!strings.Contains(strings.TrimPrefix(path, "/api/v1/cards/"), "/") &&
		r.URL.Query().Get("reveal") != "true":
		p.getCardHits++
		if p.getCardFailures > 0 {
			p.getCardFailures--
			p.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":{"code":"INTERNAL","message":"raw upstream secret canary-token-xyz pan 4242424242424242"}}`))
			return
		}
		p.mu.Unlock()
	default:
		p.mu.Unlock()
	}

	p.proxy.ServeHTTP(w, r)
}

func (p *paymentProxy) setCreatePaymentMode(mode string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.createPaymentMode = mode
}

func (p *paymentProxy) setGetCardFailures(n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.getCardFailures = n
}

func (p *paymentProxy) stats() (createHits, freezeHits, getCardHits int, keys []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.createPaymentHits, p.freezeHits, p.getCardHits, append([]string(nil), p.createIdempotencyK...)
}

func TestIssuancePersistsLast4ImmediatelyInDatabase(t *testing.T) {
	t.Run("sandbox pay stores last4 without card retrieval", func(t *testing.T) {
		resetState(t)
		tokens := mustRegisterAndLogin(t, "Owner", "issue-sandbox-last4@example.com")

		_, cardID := mustCreateFrozenCard(t, env.router, tokens.AccessToken)
		row := readStoredCardRow(t, cardID)
		if row.Status != "frozen" || !row.Last4.Valid || row.Last4.String != "4242" {
			t.Fatalf("stored card right after sandbox pay = %+v, want status=frozen last4=4242", row)
		}
	})

	t.Run("webhook payment.completed stores last4 immediately", func(t *testing.T) {
		resetState(t)
		tokens := mustRegisterAndLogin(t, "Owner", "issue-webhook-last4@example.com")

		status, _, resp := sendJSON(t, env.router, http.MethodPost, "/api/v1/cards/orders", map[string]any{"amount_minor": 1000}, tokens.AccessToken)
		if status != http.StatusCreated {
			t.Fatalf("create order: status = %d, msg = %q", status, resp.Message)
		}
		var order orderData
		decodeData(t, resp, &order)
		ppID := providerPaymentIDForOrder(t, order.ID)
		if err := env.vibed.Provider().PayPayment(context.Background(), ppID, "sandbox-pay-webhook-last4"); err != nil {
			t.Fatal(err)
		}

		body := webhookPayload(t, "evt_issue_last4_db", "payment.completed", map[string]any{
			"payment": map[string]any{"id": ppID, "status": "completed", "purpose": "card"},
		}, false)
		ws, wresp := postWebhook(t, env.router, body, signWebhook(body))
		if ws != http.StatusOK {
			t.Fatalf("webhook: status = %d, msg = %q", ws, wresp.Message)
		}

		var cardID string
		if err := env.suite.Database.DB.Conn().GetContext(context.Background(), &cardID,
			`SELECT card_id FROM card_orders WHERE id = $1`, order.ID); err != nil {
			t.Fatal(err)
		}
		row := readStoredCardRow(t, cardID)
		if row.Status != "frozen" || !row.Last4.Valid || row.Last4.String != "4242" {
			t.Fatalf("stored card right after webhook = %+v, want status=frozen last4=4242", row)
		}
		if got := countRows(t, `SELECT COUNT(*) FROM webhook_events WHERE provider_event_id = $1 AND processed_at IS NOT NULL`, "evt_issue_last4_db"); got != 1 {
			t.Fatalf("webhook event processed rows = %d, want 1", got)
		}
	})
}

func TestIssuanceLast4SyncFailureKeepsWebhookUnprocessedAndRecovers(t *testing.T) {
	resetState(t)
	tokens := mustRegisterAndLogin(t, "Owner", "issue-retry-last4@example.com")

	status, _, resp := sendJSON(t, env.router, http.MethodPost, "/api/v1/cards/orders", map[string]any{"amount_minor": 1000}, tokens.AccessToken)
	if status != http.StatusCreated {
		t.Fatalf("create order: status = %d, msg = %q", status, resp.Message)
	}
	var order orderData
	decodeData(t, resp, &order)
	ppID := providerPaymentIDForOrder(t, order.ID)
	if err := env.vibed.Provider().PayPayment(context.Background(), ppID, "sandbox-pay-retry-last4"); err != nil {
		t.Fatal(err)
	}

	proxy, srv := newPaymentProxy()
	defer srv.Close()
	proxy.setGetCardFailures(1)
	router := routerWithVibedBaseURL(t, srv.URL+"/api/v1")

	body := webhookPayload(t, "evt_last4_retry", "payment.completed", map[string]any{
		"payment": map[string]any{"id": ppID, "status": "completed", "purpose": "card"},
	}, false)

	// First delivery: card is created and frozen, but post-issue GetCard fails
	// with an upstream 500 whose body contains secrets.
	ws, wresp := postWebhook(t, router, body, signWebhook(body))
	if ws != http.StatusServiceUnavailable || wresp.Success || wresp.Message != "card provider unavailable" {
		t.Fatalf("first webhook = status %d msg %q, want 503 'card provider unavailable'", ws, wresp.Message)
	}
	rawBody, _ := json.Marshal(wresp)
	for _, leak := range []string{"canary-token-xyz", "raw upstream", "4242424242424242", "INTERNAL"} {
		if strings.Contains(string(rawBody), leak) {
			t.Fatalf("webhook error response leaked %q: %s", leak, rawBody)
		}
	}

	var cardID string
	if err := env.suite.Database.DB.Conn().GetContext(context.Background(), &cardID,
		`SELECT card_id FROM card_orders WHERE id = $1`, order.ID); err != nil {
		t.Fatal(err)
	}
	row := readStoredCardRow(t, cardID)
	if row.Status != "frozen" || (row.Last4.Valid && row.Last4.String != "") {
		t.Fatalf("card after failed last4 sync = %+v, want frozen with empty last4", row)
	}
	if got := countRows(t, `SELECT COUNT(*) FROM webhook_events WHERE provider_event_id = $1 AND processed_at IS NOT NULL`, "evt_last4_retry"); got != 0 {
		t.Fatal("failed webhook must not be marked processed")
	}

	// Redelivery of the SAME event id succeeds, fills last4, and does not create
	// a second card or call freeze again.
	ws, wresp = postWebhook(t, router, body, signWebhook(body))
	if ws != http.StatusOK || !wresp.Success {
		t.Fatalf("redelivered webhook = status %d msg %q, want 200", ws, wresp.Message)
	}
	row = readStoredCardRow(t, cardID)
	if row.Status != "frozen" || !row.Last4.Valid || row.Last4.String != "4242" {
		t.Fatalf("card after webhook redelivery = %+v, want frozen 4242", row)
	}
	if got := countRows(t, `SELECT COUNT(*) FROM virtual_cards`); got != 1 {
		t.Fatalf("virtual_cards count = %d, want 1", got)
	}
	if got := countRows(t, `SELECT COUNT(*) FROM webhook_events WHERE provider_event_id = $1 AND processed_at IS NOT NULL`, "evt_last4_retry"); got != 1 {
		t.Fatalf("processed webhook rows = %d, want 1", got)
	}
	_, freezeHits, _, _ := proxy.stats()
	if freezeHits != 1 {
		t.Fatalf("provider freeze calls across first attempt and redelivery = %d, want 1", freezeHits)
	}
}

func TestCreatePaymentMalformedProviderResponseIsSafeAndRetryable(t *testing.T) {
	for _, mode := range []string{"empty_object", "bad_json"} {
		t.Run(mode, func(t *testing.T) {
			resetState(t)
			tokens := mustRegisterAndLogin(t, "Owner", "pay-invalid-"+mode+"@example.com")

			proxy, srv := newPaymentProxy()
			defer srv.Close()
			proxy.setCreatePaymentMode(mode)
			router := routerWithVibedBaseURL(t, srv.URL+"/api/v1")

			status, _, resp := sendJSON(t, router, http.MethodPost, "/api/v1/cards/orders", map[string]any{"amount_minor": 1000}, tokens.AccessToken)
			if status != http.StatusServiceUnavailable || resp.Success || resp.Message != "card provider unavailable" {
				t.Fatalf("POST order with %s: status = %d, msg = %q, want 503 card provider unavailable", mode, status, resp.Message)
			}

			var row struct {
				ID                string  `db:"id"`
				Status            string  `db:"status"`
				IdempotencyKey    string  `db:"idempotency_key"`
				ProviderPaymentID *string `db:"provider_payment_id"`
			}
			if err := env.suite.Database.DB.Conn().GetContext(context.Background(), &row,
				`SELECT id, status, idempotency_key, provider_payment_id FROM card_orders WHERE user_id = (SELECT id FROM users WHERE email = $1)`,
				"pay-invalid-"+mode+"@example.com"); err != nil {
				t.Fatal(err)
			}
			if row.Status != "pending" || row.ProviderPaymentID != nil || row.IdempotencyKey == "" {
				t.Fatalf("order after malformed provider payment = %+v, want pending with NULL provider_payment_id and saved key", row)
			}

			// Provider recovers; client polls GET /cards/orders/{id} and order completes creation.
			proxy.setCreatePaymentMode("")
			status, _, resp = sendJSON(t, router, http.MethodGet, "/api/v1/cards/orders/"+row.ID, nil, tokens.AccessToken)
			if status != http.StatusOK || !resp.Success {
				t.Fatalf("GET retry with %s recovered: status = %d, msg = %q", mode, status, resp.Message)
			}
			var st orderStatusData
			decodeData(t, resp, &st)
			if st.Status != "waiting" {
				t.Fatalf("order status after retry = %q, want waiting", st.Status)
			}

			createHits, _, _, keys := proxy.stats()
			if createHits != 2 || len(keys) != 2 || keys[0] != row.IdempotencyKey || keys[1] != row.IdempotencyKey {
				t.Fatalf("POST /payments hits = %d, Idempotency-Key headers = %v, want 2 requests with saved key %q", createHits, keys, row.IdempotencyKey)
			}
			if providerPaymentIDForOrder(t, row.ID) == "" {
				t.Fatal("provider payment id still missing after successful retry")
			}
		})
	}
}

func TestTopUpOrderWithCorruptCardProviderIDIsSafe500WithoutProviderCall(t *testing.T) {
	resetState(t)
	tokens := mustRegisterAndLogin(t, "Owner", "topup-corrupt@example.com")
	_, cardID := mustCreateFrozenCard(t, env.router, tokens.AccessToken)

	proxy, srv := newPaymentProxy()
	defer srv.Close()
	router := routerWithVibedBaseURL(t, srv.URL+"/api/v1")

	// Corrupt the stored provider_card_id after the card row exists.
	execSQL(t, `UPDATE virtual_cards SET provider_card_id = '' WHERE id = $1`, cardID)
	beforeHits, _, _, _ := proxy.stats()

	// 1) Creating a brand-new top-up order must fail with generic 500 and save no order.
	status, rec := sendRawRequest(t, router, http.MethodPost, "/api/v1/cards/orders", map[string]any{"amount_minor": 500, "card_id": cardID}, tokens.AccessToken)
	if status != http.StatusInternalServerError {
		t.Fatalf("corrupt top-up create: status = %d, want 500; body = %s", status, rec.Body.String())
	}
	var resp envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Success || resp.Message != "internal server error" {
		t.Fatalf("corrupt top-up envelope = %+v, want generic 500", resp)
	}
	if strings.Contains(rec.Body.String(), "provider card id") || strings.Contains(rec.Body.String(), "last4") {
		t.Fatalf("corrupt top-up leaked internal validation text: %s", rec.Body.String())
	}
	if got := countRows(t, `SELECT COUNT(*) FROM card_orders WHERE purpose = 'topup'`); got != 0 {
		t.Fatalf("orphan top-up orders saved = %d, want 0", got)
	}

	// 2) Retrying a pre-existing pending top-up order through GetOrder must also
	// fail safely without calling POST /payments or panicking.
	execSQL(t, `
		INSERT INTO card_orders (id, user_id, provider_payment_id, purpose, amount_minor, status, idempotency_key, card_id)
		SELECT 'cord_top_corrupt1', user_id, NULL, 'topup', 500, 'pending', 'idem_top_corrupt1', id
		FROM virtual_cards WHERE id = $1
	`, cardID)
	status, rec = sendRawRequest(t, router, http.MethodGet, "/api/v1/cards/orders/cord_top_corrupt1", nil, tokens.AccessToken)
	if status != http.StatusInternalServerError {
		t.Fatalf("corrupt top-up retry: status = %d, want 500; body = %s", status, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Success || resp.Message != "internal server error" {
		t.Fatalf("corrupt top-up retry envelope = %+v, want generic 500", resp)
	}

	afterHits, _, _, _ := proxy.stats()
	if afterHits != beforeHits {
		t.Fatalf("provider POST /payments called %d times for corrupt card; want 0", afterHits-beforeHits)
	}

	var orderRow struct {
		Status            string  `db:"status"`
		ProviderPaymentID *string `db:"provider_payment_id"`
	}
	if err := env.suite.Database.DB.Conn().GetContext(context.Background(), &orderRow,
		`SELECT status, provider_payment_id FROM card_orders WHERE id = $1`, "cord_top_corrupt1"); err != nil {
		t.Fatal(err)
	}
	if orderRow.Status != "pending" || orderRow.ProviderPaymentID != nil {
		t.Fatalf("corrupt top-up order state changed = %+v", orderRow)
	}
}
