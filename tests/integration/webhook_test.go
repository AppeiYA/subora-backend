package integration_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	app "github.com/AppeiYA/subora-backend/internal"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/config"
)

const testWebhookSecret = "whsec_integration_test"

func signWebhook(body []byte) string {
	mac := hmac.New(sha256.New, []byte(testWebhookSecret))
	_, _ = mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func webhookPayload(t *testing.T, id, typ string, data any, livemode bool) []byte {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"id":         id,
		"type":       typ,
		"created_at": "2027-01-01T00:00:00Z",
		"livemode":   livemode,
		"data":       data,
	})
	if err != nil {
		t.Fatalf("marshal webhook payload: %v", err)
	}
	return body
}

func postWebhook(t *testing.T, router *gin.Engine, body []byte, signature string) (int, envelope) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/webhooks/vibed", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Vibed-Signature", signature)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	var resp envelope
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	}
	return rec.Code, resp
}

func TestWebhookPaymentCompletedFreezesCardAndDeduplicates(t *testing.T) {
	resetState(t)

	tokens := mustRegisterAndLogin(t, "Ada Lovelace", "ada@example.com")
	token := tokens.AccessToken

	// Create an order, but do not pay through our API: simulate the provider
	// completing the payment first, then deliver the signed webhook.
	status, _, resp := sendJSON(t, env.router, http.MethodPost, "/api/v1/cards/orders", map[string]any{"amount_minor": 1000}, token)
	if status != http.StatusCreated {
		t.Fatalf("create order: status = %d, want 201; message = %q", status, resp.Message)
	}
	var order orderData
	decodeData(t, resp, &order)
	providerPaymentID := providerPaymentIDForOrder(t, order.ID)
	if err := env.vibed.Provider().PayPayment(context.Background(), providerPaymentID, "sandbox-pay"); err != nil {
		t.Fatalf("fake provider PayPayment: %v", err)
	}

	body := webhookPayload(t, "evt_payment_completed", "payment.completed", map[string]any{
		"payment": map[string]any{"id": providerPaymentID, "status": "completed", "purpose": "card"},
	}, false)

	// Bad signature is rejected and nothing is stored.
	status, _ = postWebhook(t, env.router, body, strings.Repeat("ab", 32))
	if status != http.StatusUnauthorized {
		t.Fatalf("bad signature: status = %d, want 401", status)
	}
	if got := countRows(t, `SELECT COUNT(*) FROM webhook_events`); got != 0 {
		t.Fatalf("webhook_events after bad signature = %d, want 0", got)
	}
	if got := countRows(t, `SELECT COUNT(*) FROM virtual_cards`); got != 0 {
		t.Fatalf("virtual_cards after bad signature = %d, want 0", got)
	}

	// Valid signature confirms with GetPayment, creates our card, then freezes it.
	status, resp = postWebhook(t, env.router, body, signWebhook(body))
	if status != http.StatusOK {
		t.Fatalf("payment.completed webhook: status = %d, want 200; message = %q", status, resp.Message)
	}

	var orderRow struct {
		Status string  `db:"status"`
		CardID *string `db:"card_id"`
	}
	if err := env.suite.Database.DB.Conn().GetContext(
		context.Background(), &orderRow,
		`SELECT status, card_id FROM card_orders WHERE id = $1`, order.ID,
	); err != nil {
		t.Fatalf("query order: %v", err)
	}
	if orderRow.Status != "completed" || orderRow.CardID == nil {
		t.Fatalf("order row after webhook = %+v, want completed with card_id", orderRow)
	}
	cardID := *orderRow.CardID

	var cardRow struct {
		Status         string  `db:"status"`
		Last4          *string `db:"last4"`
		ProviderCardID string  `db:"provider_card_id"`
	}
	if err := env.suite.Database.DB.Conn().GetContext(
		context.Background(), &cardRow,
		`SELECT status, last4, provider_card_id FROM virtual_cards WHERE id = $1`, cardID,
	); err != nil {
		t.Fatalf("query card: %v", err)
	}
	if cardRow.Status != "frozen" {
		t.Fatalf("card status after issue = %q, want frozen", cardRow.Status)
	}
	providerCard, err := env.vibed.Provider().GetCard(context.Background(), cardRow.ProviderCardID)
	if err != nil {
		t.Fatalf("provider GetCard: %v", err)
	}
	if providerCard.Status != "frozen" || !providerCard.Frozen {
		t.Fatalf("provider card after webhook = %+v, want frozen", providerCard)
	}

	var processedAt *string
	if err := env.suite.Database.DB.Conn().GetContext(
		context.Background(), &processedAt,
		`SELECT processed_at::text FROM webhook_events WHERE provider_event_id = $1`, "evt_payment_completed",
	); err != nil {
		t.Fatalf("query webhook event: %v", err)
	}
	if processedAt == nil {
		t.Fatal("webhook event was not marked processed")
	}

	// The same event again is acknowledged but not processed again.
	status, resp = postWebhook(t, env.router, body, signWebhook(body))
	if status != http.StatusOK {
		t.Fatalf("repeated webhook: status = %d, want 200; message = %q", status, resp.Message)
	}
	if got := countRows(t, `SELECT COUNT(*) FROM virtual_cards`); got != 1 {
		t.Fatalf("virtual_cards after repeated event = %d, want 1", got)
	}
	if got := countRows(t, `SELECT COUNT(*) FROM webhook_events`); got != 1 {
		t.Fatalf("webhook_events after repeated event = %d, want 1", got)
	}

	// payment.failed updates another order.
	status, _, resp = sendJSON(t, env.router, http.MethodPost, "/api/v1/cards/orders", map[string]any{"amount_minor": 1000}, token)
	if status != http.StatusCreated {
		t.Fatalf("create second order: status = %d, want 201; message = %q", status, resp.Message)
	}
	var order2 orderData
	decodeData(t, resp, &order2)
	payment2 := providerPaymentIDForOrder(t, order2.ID)
	failedBody := webhookPayload(t, "evt_payment_failed", "payment.failed", map[string]any{
		"payment": map[string]any{"id": payment2, "status": "failed"},
	}, false)
	status, resp = postWebhook(t, env.router, failedBody, signWebhook(failedBody))
	if status != http.StatusOK {
		t.Fatalf("payment.failed webhook: status = %d, want 200; message = %q", status, resp.Message)
	}
	var failedStatus string
	if err := env.suite.Database.DB.Conn().GetContext(
		context.Background(), &failedStatus,
		`SELECT status FROM card_orders WHERE id = $1`, order2.ID,
	); err != nil {
		t.Fatalf("query order2 status: %v", err)
	}
	if failedStatus != "failed" {
		t.Fatalf("order2 status = %q, want failed", failedStatus)
	}

	// card.failed marks the card failed.
	cardFailedBody := webhookPayload(t, "evt_card_failed", "card.failed", map[string]any{
		"card_id": cardRow.ProviderCardID, "status": "failed",
	}, false)
	status, resp = postWebhook(t, env.router, cardFailedBody, signWebhook(cardFailedBody))
	if status != http.StatusOK {
		t.Fatalf("card.failed webhook: status = %d, want 200; message = %q", status, resp.Message)
	}
	var cardStatus string
	if err := env.suite.Database.DB.Conn().GetContext(
		context.Background(), &cardStatus,
		`SELECT status FROM virtual_cards WHERE id = $1`, cardID,
	); err != nil {
		t.Fatalf("query card status: %v", err)
	}
	if cardStatus != "failed" {
		t.Fatalf("card status after card.failed = %q, want failed", cardStatus)
	}

	// card.otp carries a code and must still be acknowledged without storing it.
	otpBody := webhookPayload(t, "evt_card_otp", "card.otp", map[string]any{
		"card_id": cardRow.ProviderCardID, "code": "482913", "kind": "payment_3ds",
	}, false)
	status, resp = postWebhook(t, env.router, otpBody, signWebhook(otpBody))
	if status != http.StatusOK {
		t.Fatalf("card.otp webhook: status = %d, want 200; message = %q", status, resp.Message)
	}
	if got := countRows(t, `SELECT COUNT(*) FROM webhook_events WHERE processed_at IS NOT NULL`); got != 4 {
		t.Fatalf("processed webhook events = %d, want 4", got)
	}
}

func TestWebhookLiveKeyRejectsTestEvents(t *testing.T) {
	resetState(t)

	tokens := mustRegisterAndLogin(t, "Ada Lovelace", "ada@example.com")
	token := tokens.AccessToken

	status, _, resp := sendJSON(t, env.router, http.MethodPost, "/api/v1/cards/orders", map[string]any{"amount_minor": 1000}, token)
	if status != http.StatusCreated {
		t.Fatalf("create order: status = %d, want 201; message = %q", status, resp.Message)
	}
	var order orderData
	decodeData(t, resp, &order)
	providerPaymentID := providerPaymentIDForOrder(t, order.ID)
	if err := env.vibed.Provider().PayPayment(context.Background(), providerPaymentID, "sandbox-pay"); err != nil {
		t.Fatalf("fake provider PayPayment: %v", err)
	}

	prodCfg := *env.cfg
	prodCfg.App.Env = config.ProdEnv
	prodCfg.Vibed = env.cfg.Vibed
	prodCfg.Vibed.APIKey = "vbd_live_integration_key"
	prodRouter, err := app.BuildRouter(&prodCfg, env.suite.Database.DB, env.suite.Redis.Redis)
	if err != nil {
		t.Fatalf("build production router: %v", err)
	}

	// A live key rejects livemode:false events before claiming them.
	testEvent := webhookPayload(t, "evt_live_rejected", "payment.completed", map[string]any{
		"payment": map[string]any{"id": providerPaymentID, "status": "completed"},
	}, false)
	status, resp = postWebhook(t, prodRouter, testEvent, signWebhook(testEvent))
	if status != http.StatusBadRequest {
		t.Fatalf("livemode:false on live key: status = %d, want 400; message = %q", status, resp.Message)
	}
	if got := countRows(t, `SELECT COUNT(*) FROM webhook_events`); got != 0 {
		t.Fatalf("webhook_events after rejected live event = %d, want 0", got)
	}
	if got := countRows(t, `SELECT COUNT(*) FROM virtual_cards`); got != 0 {
		t.Fatalf("virtual_cards after rejected live event = %d, want 0", got)
	}

	// A live event with livemode:true is processed normally.
	liveEvent := webhookPayload(t, "evt_live_ok", "payment.completed", map[string]any{
		"payment": map[string]any{"id": providerPaymentID, "status": "completed"},
	}, true)
	status, resp = postWebhook(t, prodRouter, liveEvent, signWebhook(liveEvent))
	if status != http.StatusOK {
		t.Fatalf("livemode:true on live key: status = %d, want 200; message = %q", status, resp.Message)
	}
	if got := countRows(t, `SELECT COUNT(*) FROM virtual_cards`); got != 1 {
		t.Fatalf("virtual_cards after live event = %d, want 1", got)
	}
	var cardStatus string
	if err := env.suite.Database.DB.Conn().GetContext(
		context.Background(), &cardStatus,
		`SELECT status FROM virtual_cards LIMIT 1`,
	); err != nil {
		t.Fatalf("query card status: %v", err)
	}
	if cardStatus != "frozen" {
		t.Fatalf("card status after live event = %q, want frozen", cardStatus)
	}
}
