package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	app "github.com/AppeiYA/subora-backend/internal"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/config"
)

type orderData struct {
	ID             string  `json:"id"`
	Status         string  `json:"status"`
	CardID         *string `json:"card_id"`
	CheckoutURL    string  `json:"checkout_url"`
	PayAddress     string  `json:"pay_address"`
	PayAmount      string  `json:"pay_amount"`
	PayAmountMinor int64   `json:"pay_amount_minor"`
	PayCurrency    string  `json:"pay_currency"`
	PayNetwork     string  `json:"pay_network"`
	ExpiresAt      string  `json:"expires_at"`
}

type orderStatusData struct {
	ID     string  `json:"id"`
	Status string  `json:"status"`
	CardID *string `json:"card_id"`
}

type cardData struct {
	ID           string `json:"id"`
	Status       string `json:"status"`
	Last4        string `json:"last4"`
	BalanceMinor int64  `json:"balance_minor"`
}

type pricingData struct {
	OnlineCard struct {
		CardIssueMinor     int64  `json:"card_issue_minor"`
		TopupFeePercent    string `json:"topup_fee_percent"`
		TopupFixedFeeMinor int64  `json:"topup_fixed_fee_minor"`
		TopupMinMinor      int64  `json:"topup_min_minor"`
	} `json:"online_card"`
}

type revealData struct {
	Number         string `json:"number"`
	CVV            string `json:"cvv"`
	Expiry         string `json:"expiry"`
	BillingAddress string `json:"billing_address"`
	DetailsURL     string `json:"details_url"`
}

type codesData struct {
	Codes            []map[string]any `json:"codes"`
	WalletCodeStatus string           `json:"wallet_code_status"`
}

type transactionData struct {
	ID            string  `json:"id"`
	Description   string  `json:"description"`
	AmountMinor   int64   `json:"amount_minor"`
	Status        string  `json:"status"`
	DeclineReason *string `json:"decline_reason"`
}

type sandboxTransactionData struct {
	ID            string  `json:"id"`
	Status        string  `json:"status"`
	DeclineReason *string `json:"decline_reason"`
}

func mustCreateSubscription(t *testing.T, router *gin.Engine, accessToken string) string {
	t.Helper()
	status, _, resp := sendJSON(
		t, router, http.MethodPost, "/api/v1/subscriptions",
		createSubscriptionBody("Streaming Plan", 1999, "USD", "monthly", "2027-01-15", false),
		accessToken,
	)
	if status != http.StatusCreated {
		t.Fatalf("create subscription: status = %d, want 201; message = %q", status, resp.Message)
	}
	var sub subscriptionData
	if err := json.Unmarshal(resp.Data, &sub); err != nil {
		t.Fatalf("decode subscription: %v", err)
	}
	return sub.ID
}

// mustCreateFrozenCard creates an online card through the real API routes:
// create the order, then pay it through the sandbox simulation route.
func mustCreateFrozenCard(t *testing.T, router *gin.Engine, accessToken string) (orderID, cardID string) {
	t.Helper()
	status, _, resp := sendJSON(t, router, http.MethodPost, "/api/v1/cards/orders", map[string]any{"amount_minor": 1000}, accessToken)
	if status != http.StatusCreated {
		t.Fatalf("create card order: status = %d, want 201; message = %q", status, resp.Message)
	}
	var order orderData
	if err := json.Unmarshal(resp.Data, &order); err != nil {
		t.Fatalf("decode card order: %v", err)
	}
	status, _, resp = sendJSON(t, router, http.MethodPost, "/api/v1/dev/cards/orders/"+order.ID+"/pay", nil, accessToken)
	if status != http.StatusOK {
		t.Fatalf("sandbox pay order: status = %d, want 200; message = %q", status, resp.Message)
	}
	var paid orderStatusData
	if err := json.Unmarshal(resp.Data, &paid); err != nil {
		t.Fatalf("decode paid order: %v", err)
	}
	if paid.CardID == nil || *paid.CardID == "" {
		t.Fatalf("paid order has no card id: %+v", paid)
	}
	return order.ID, *paid.CardID
}

func providerPaymentIDForOrder(t *testing.T, orderID string) string {
	t.Helper()
	var providerPaymentID *string
	err := env.suite.Database.DB.Conn().GetContext(
		context.Background(),
		&providerPaymentID,
		`SELECT provider_payment_id FROM card_orders WHERE id = $1`,
		orderID,
	)
	if err != nil {
		t.Fatalf("query provider payment id for order %s: %v", orderID, err)
	}
	if providerPaymentID == nil || *providerPaymentID == "" {
		t.Fatalf("order %s has no provider payment id", orderID)
	}
	return *providerPaymentID
}

func providerCardIDForCard(t *testing.T, cardID string) string {
	t.Helper()
	var providerCardID string
	err := env.suite.Database.DB.Conn().GetContext(
		context.Background(),
		&providerCardID,
		`SELECT provider_card_id FROM virtual_cards WHERE id = $1`,
		cardID,
	)
	if err != nil {
		t.Fatalf("query provider card id for card %s: %v", cardID, err)
	}
	return providerCardID
}

func sendRawRequest(
	t *testing.T,
	router *gin.Engine,
	method, path string,
	body any,
	accessToken string,
) (int, *httptest.ResponseRecorder) {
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
	return rec.Code, rec
}

func decodeData(t *testing.T, resp envelope, out any) {
	t.Helper()
	if err := json.Unmarshal(resp.Data, out); err != nil {
		t.Fatalf("decode response data: %v; raw: %s", err, string(resp.Data))
	}
}

func TestCardModuleFlow(t *testing.T) {
	resetState(t)

	tokens := mustRegisterAndLogin(t, "Ada Lovelace", "ada@example.com")
	token := tokens.AccessToken
	subID := mustCreateSubscription(t, env.router, token)

	// Pricing comes from the provider and uses cents, never floats.
	status, _, resp := sendJSON(t, env.router, http.MethodGet, "/api/v1/cards/pricing", nil, token)
	if status != http.StatusOK {
		t.Fatalf("pricing: status = %d, want 200; message = %q", status, resp.Message)
	}
	var pricing pricingData
	decodeData(t, resp, &pricing)
	if pricing.OnlineCard.CardIssueMinor != 1005 || pricing.OnlineCard.TopupFeePercent != "3.8" ||
		pricing.OnlineCard.TopupFixedFeeMinor != 10 || pricing.OnlineCard.TopupMinMinor != 500 {
		t.Fatalf("pricing = %+v, want online prices from GET /pricing", pricing.OnlineCard)
	}

	// Create a new online card order.
	status, _, resp = sendJSON(t, env.router, http.MethodPost, "/api/v1/cards/orders", map[string]any{"amount_minor": 1000}, token)
	if status != http.StatusCreated {
		t.Fatalf("create order: status = %d, want 201; message = %q", status, resp.Message)
	}
	var order orderData
	decodeData(t, resp, &order)
	if !strings.HasPrefix(order.ID, "cord-") || order.Status != "waiting" {
		t.Fatalf("order = %+v", order)
	}
	if order.CheckoutURL == "" || order.PayAddress == "" || order.PayAmount != "20.53" ||
		order.PayAmountMinor != 2053 || order.ExpiresAt == "" || order.PayCurrency != "USDC" {
		t.Fatalf("order payment fields = %+v", order)
	}
	if order.CardID != nil {
		t.Fatalf("new card order must not have a card id yet")
	}

	// Polling the order before payment returns waiting.
	status, _, resp = sendJSON(t, env.router, http.MethodGet, "/api/v1/cards/orders/"+order.ID, nil, token)
	if status != http.StatusOK {
		t.Fatalf("get order: status = %d, want 200; message = %q", status, resp.Message)
	}
	var orderStatus orderStatusData
	decodeData(t, resp, &orderStatus)
	if orderStatus.Status != "waiting" || orderStatus.CardID != nil {
		t.Fatalf("order before pay = %+v", orderStatus)
	}

	// Pay through the sandbox simulation route. The order reconciles and the
	// card is created frozen.
	status, _, resp = sendJSON(t, env.router, http.MethodPost, "/api/v1/dev/cards/orders/"+order.ID+"/pay", nil, token)
	if status != http.StatusOK {
		t.Fatalf("sandbox pay: status = %d, want 200; message = %q", status, resp.Message)
	}
	decodeData(t, resp, &orderStatus)
	if orderStatus.Status != "completed" || orderStatus.CardID == nil {
		t.Fatalf("order after pay = %+v", orderStatus)
	}
	cardID := *orderStatus.CardID

	// GET order also reconciles and reports the card.
	status, _, resp = sendJSON(t, env.router, http.MethodGet, "/api/v1/cards/orders/"+order.ID, nil, token)
	if status != http.StatusOK {
		t.Fatalf("get order after pay: status = %d, want 200; message = %q", status, resp.Message)
	}
	var settled orderStatusData
	decodeData(t, resp, &settled)
	if settled.Status != "completed" || settled.CardID == nil || *settled.CardID != cardID {
		t.Fatalf("settled order = %+v, want completed with card %s", settled, cardID)
	}

	// The card is frozen after issue.
	status, _, resp = sendJSON(t, env.router, http.MethodGet, "/api/v1/cards", nil, token)
	if status != http.StatusOK {
		t.Fatalf("list cards: status = %d, want 200; message = %q", status, resp.Message)
	}
	var cards []cardData
	decodeData(t, resp, &cards)
	if len(cards) != 1 || cards[0].ID != cardID || cards[0].Status != "frozen" ||
		cards[0].Last4 != "4242" || cards[0].BalanceMinor != 1000 {
		t.Fatalf("cards = %+v, want one frozen card with balance 1000", cards)
	}

	status, _, resp = sendJSON(t, env.router, http.MethodGet, "/api/v1/cards/"+cardID, nil, token)
	if status != http.StatusOK {
		t.Fatalf("get card: status = %d, want 200; message = %q", status, resp.Message)
	}
	var card cardData
	decodeData(t, resp, &card)
	if card.Status != "frozen" || card.Last4 != "4242" || card.BalanceMinor != 1000 {
		t.Fatalf("card = %+v", card)
	}

	// Reveal returns card details with Cache-Control: no-store.
	status, header, resp := sendJSON(t, env.router, http.MethodPost, "/api/v1/cards/"+cardID+"/reveal", nil, token)
	if status != http.StatusOK {
		t.Fatalf("reveal: status = %d, want 200; message = %q", status, resp.Message)
	}
	if got := header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("reveal Cache-Control = %q, want no-store", got)
	}
	var revealed revealData
	decodeData(t, resp, &revealed)
	if revealed.Number != "4242424242424242" || revealed.CVV != "123" || revealed.Expiry != "12/29" || revealed.BillingAddress == "" {
		t.Fatalf("revealed = %+v", revealed)
	}

	// Codes also use Cache-Control: no-store.
	status, header, resp = sendJSON(t, env.router, http.MethodGet, "/api/v1/cards/"+cardID+"/codes", nil, token)
	if status != http.StatusOK {
		t.Fatalf("codes: status = %d, want 200; message = %q", status, resp.Message)
	}
	if got := header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("codes Cache-Control = %q, want no-store", got)
	}
	var codes codesData
	decodeData(t, resp, &codes)
	if codes.Codes == nil {
		t.Error("codes must be an array, got nil")
	}

	status, _, resp = sendJSON(t, env.router, http.MethodGet, "/api/v1/cards/"+cardID+"/transactions", nil, token)
	if status != http.StatusOK {
		t.Fatalf("transactions: status = %d, want 200; message = %q", status, resp.Message)
	}
	var transactions []transactionData
	decodeData(t, resp, &transactions)
	if len(transactions) != 0 {
		t.Fatalf("initial transactions = %+v, want empty", transactions)
	}

	// Unfreeze and freeze round-trip.
	status, _, resp = sendJSON(t, env.router, http.MethodPost, "/api/v1/cards/"+cardID+"/unfreeze", nil, token)
	if status != http.StatusOK {
		t.Fatalf("unfreeze: status = %d, want 200; message = %q", status, resp.Message)
	}
	decodeData(t, resp, &card)
	if card.Status != "active" {
		t.Fatalf("unfrozen card status = %q, want active", card.Status)
	}
	status, _, resp = sendJSON(t, env.router, http.MethodPost, "/api/v1/cards/"+cardID+"/freeze", nil, token)
	if status != http.StatusOK {
		t.Fatalf("freeze: status = %d, want 200; message = %q", status, resp.Message)
	}
	decodeData(t, resp, &card)
	if card.Status != "frozen" {
		t.Fatalf("frozen card status = %q, want frozen", card.Status)
	}

	// Attach the card to a subscription.
	status, _, resp = sendJSON(t, env.router, http.MethodPut, "/api/v1/subscriptions/"+subID+"/card", map[string]any{"card_id": cardID}, token)
	if status != http.StatusOK {
		t.Fatalf("assign card: status = %d, want 200; message = %q", status, resp.Message)
	}
	var sub subscriptionData
	decodeData(t, resp, &sub)
	if sub.CardID == nil || *sub.CardID != cardID {
		t.Fatalf("subscription card_id = %v, want %s", sub.CardID, cardID)
	}

	// Top up the card with a second customer payment.
	status, _, resp = sendJSON(t, env.router, http.MethodPost, "/api/v1/cards/orders", map[string]any{"amount_minor": 500, "card_id": cardID}, token)
	if status != http.StatusCreated {
		t.Fatalf("create top-up order: status = %d, want 201; message = %q", status, resp.Message)
	}
	var topupOrder orderData
	decodeData(t, resp, &topupOrder)
	if topupOrder.Status != "waiting" || topupOrder.CardID == nil || *topupOrder.CardID != cardID {
		t.Fatalf("top-up order = %+v", topupOrder)
	}
	status, _, resp = sendJSON(t, env.router, http.MethodPost, "/api/v1/dev/cards/orders/"+topupOrder.ID+"/pay", nil, token)
	if status != http.StatusOK {
		t.Fatalf("pay top-up: status = %d, want 200; message = %q", status, resp.Message)
	}
	decodeData(t, resp, &orderStatus)
	if orderStatus.Status != "completed" || orderStatus.CardID == nil || *orderStatus.CardID != cardID {
		t.Fatalf("top-up paid status = %+v", orderStatus)
	}
	status, _, resp = sendJSON(t, env.router, http.MethodGet, "/api/v1/cards/"+cardID, nil, token)
	if status != http.StatusOK {
		t.Fatalf("get card after top-up: status = %d, want 200; message = %q", status, resp.Message)
	}
	decodeData(t, resp, &card)
	if card.BalanceMinor != 1500 {
		t.Fatalf("balance after top-up = %d, want 1500", card.BalanceMinor)
	}

	// Sandbox transactions: a frozen card declines, an active card approves.
	status, _, resp = sendJSON(t, env.router, http.MethodPost, "/api/v1/dev/cards/"+cardID+"/transactions", map[string]any{
		"amount_minor": 500, "merchant": "AMAZON", "outcome": "approved",
	}, token)
	if status != http.StatusOK {
		t.Fatalf("sandbox transaction frozen: status = %d, want 200; message = %q", status, resp.Message)
	}
	var tx sandboxTransactionData
	decodeData(t, resp, &tx)
	if tx.Status != "declined" || tx.DeclineReason == nil {
		t.Fatalf("frozen card transaction = %+v, want declined with reason", tx)
	}

	status, _, resp = sendJSON(t, env.router, http.MethodPost, "/api/v1/cards/"+cardID+"/unfreeze", nil, token)
	if status != http.StatusOK {
		t.Fatalf("unfreeze before transaction: status = %d, want 200; message = %q", status, resp.Message)
	}
	status, _, resp = sendJSON(t, env.router, http.MethodPost, "/api/v1/dev/cards/"+cardID+"/transactions", map[string]any{
		"amount_minor": 500, "merchant": "AMAZON", "outcome": "approved",
	}, token)
	if status != http.StatusOK {
		t.Fatalf("sandbox transaction active: status = %d, want 200; message = %q", status, resp.Message)
	}
	decodeData(t, resp, &tx)
	if tx.Status != "success" {
		t.Fatalf("active card transaction = %+v, want success", tx)
	}

	status, _, resp = sendJSON(t, env.router, http.MethodGet, "/api/v1/cards/"+cardID+"/transactions", nil, token)
	if status != http.StatusOK {
		t.Fatalf("transactions after sandbox: status = %d, want 200; message = %q", status, resp.Message)
	}
	decodeData(t, resp, &transactions)
	if len(transactions) != 2 {
		t.Fatalf("transactions = %+v, want 2", transactions)
	}
	for _, item := range transactions {
		if item.AmountMinor != -500 {
			t.Errorf("transaction amount = %d, want -500 (negative for purchases)", item.AmountMinor)
		}
	}

	// Dev activate route exists outside production and works for the owner.
	status, _, resp = sendJSON(t, env.router, http.MethodPost, "/api/v1/dev/cards/"+cardID+"/activate", nil, token)
	if status != http.StatusOK {
		t.Fatalf("dev activate: status = %d, want 200; message = %q", status, resp.Message)
	}
}

func TestCardIsolationBetweenUsers(t *testing.T) {
	resetState(t)

	tokensA := mustRegisterAndLogin(t, "User A", "user-a@example.com")
	tokensB := mustRegisterAndLogin(t, "User B", "user-b@example.com")
	orderA, cardA := mustCreateFrozenCard(t, env.router, tokensA.AccessToken)
	_, cardB := mustCreateFrozenCard(t, env.router, tokensB.AccessToken)
	subA := mustCreateSubscription(t, env.router, tokensA.AccessToken)

	denied := []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{"get card", http.MethodGet, "/api/v1/cards/" + cardA, nil},
		{"freeze card", http.MethodPost, "/api/v1/cards/" + cardA + "/freeze", nil},
		{"unfreeze card", http.MethodPost, "/api/v1/cards/" + cardA + "/unfreeze", nil},
		{"reveal card", http.MethodPost, "/api/v1/cards/" + cardA + "/reveal", nil},
		{"codes", http.MethodGet, "/api/v1/cards/" + cardA + "/codes", nil},
		{"transactions", http.MethodGet, "/api/v1/cards/" + cardA + "/transactions", nil},
		{"topup order", http.MethodPost, "/api/v1/cards/orders", map[string]any{"amount_minor": 500, "card_id": cardA}},
		{"get order", http.MethodGet, "/api/v1/cards/orders/" + orderA, nil},
		{"dev pay order", http.MethodPost, "/api/v1/dev/cards/orders/" + orderA + "/pay", nil},
		{"dev transaction", http.MethodPost, "/api/v1/dev/cards/" + cardA + "/transactions", map[string]any{"amount_minor": 100}},
		{"dev activate", http.MethodPost, "/api/v1/dev/cards/" + cardA + "/activate", nil},
		{"assign someone else's card to own subscription", http.MethodPut, "/api/v1/subscriptions/" + subA + "/card", map[string]any{"card_id": cardB}},
		{"assign other card to someone else's subscription", http.MethodPut, "/api/v1/subscriptions/" + subA + "/card", map[string]any{"card_id": cardB}},
	}
	for _, tc := range denied {
		token := tokensB.AccessToken
		if tc.name == "assign other card to someone else's subscription" {
			token = tokensA.AccessToken
		}
		t.Run(tc.name, func(t *testing.T) {
			status, _, resp := sendJSON(t, env.router, tc.method, tc.path, tc.body, token)
			if status != http.StatusNotFound {
				t.Fatalf("%s: status = %d, want 404; message = %q", tc.name, status, resp.Message)
			}
		})
	}

	// User B only sees its own card.
	status, _, resp := sendJSON(t, env.router, http.MethodGet, "/api/v1/cards", nil, tokensB.AccessToken)
	if status != http.StatusOK {
		t.Fatalf("list B cards: status = %d, want 200; message = %q", status, resp.Message)
	}
	var cardsB []cardData
	decodeData(t, resp, &cardsB)
	if len(cardsB) != 1 || cardsB[0].ID != cardB {
		t.Fatalf("user B cards = %+v, want only %s", cardsB, cardB)
	}

	// User A can still reveal its own card.
	status, _, resp = sendJSON(t, env.router, http.MethodPost, "/api/v1/cards/"+cardA+"/reveal", nil, tokensA.AccessToken)
	if status != http.StatusOK {
		t.Fatalf("owner reveal: status = %d, want 200; message = %q", status, resp.Message)
	}
}

func TestGetCardOrderReturnsPaymentFieldsUntilFinal(t *testing.T) {
	resetState(t)

	tokensA := mustRegisterAndLogin(t, "User A", "user-a@example.com")
	tokensB := mustRegisterAndLogin(t, "User B", "user-b@example.com")

	status, _, resp := sendJSON(t, env.router, http.MethodPost, "/api/v1/cards/orders", map[string]any{"amount_minor": 1000}, tokensA.AccessToken)
	if status != http.StatusCreated {
		t.Fatalf("create order: status = %d, want 201; message = %q", status, resp.Message)
	}
	var created orderData
	decodeData(t, resp, &created)

	status, _, resp = sendJSON(t, env.router, http.MethodGet, "/api/v1/cards/orders/"+created.ID, nil, tokensA.AccessToken)
	if status != http.StatusOK {
		t.Fatalf("get order: status = %d, want 200; message = %q", status, resp.Message)
	}
	var fetched orderData
	decodeData(t, resp, &fetched)
	if fetched.Status == "completed" || fetched.Status == "failed" || fetched.Status == "expired" || fetched.Status == "underpaid" {
		t.Fatalf("unpaid order status = %q, want non-final", fetched.Status)
	}
	if fetched.CheckoutURL != created.CheckoutURL || fetched.PayAddress != created.PayAddress ||
		fetched.PayAmount != created.PayAmount || fetched.PayAmountMinor != created.PayAmountMinor ||
		fetched.PayCurrency != created.PayCurrency || fetched.PayNetwork != created.PayNetwork ||
		fetched.ExpiresAt != created.ExpiresAt {
		t.Fatalf("fetched payment fields = %+v, want match creation %+v", fetched, created)
	}

	status, _, resp = sendJSON(t, env.router, http.MethodGet, "/api/v1/cards/orders/"+created.ID, nil, tokensB.AccessToken)
	if status != http.StatusNotFound {
		t.Fatalf("other user get order: status = %d, want 404; message = %q", status, resp.Message)
	}

	status, _, resp = sendJSON(t, env.router, http.MethodPost, "/api/v1/dev/cards/orders/"+created.ID+"/pay", nil, tokensA.AccessToken)
	if status != http.StatusOK {
		t.Fatalf("sandbox pay order: status = %d, want 200; message = %q", status, resp.Message)
	}
	status, _, resp = sendJSON(t, env.router, http.MethodGet, "/api/v1/cards/orders/"+created.ID, nil, tokensA.AccessToken)
	if status != http.StatusOK {
		t.Fatalf("get final order: status = %d, want 200; message = %q", status, resp.Message)
	}
	var final orderData
	decodeData(t, resp, &final)
	if final.Status != "completed" {
		t.Fatalf("final order status = %q, want completed", final.Status)
	}
	if final.CheckoutURL != "" || final.PayAddress != "" || final.PayAmount != "" ||
		final.PayCurrency != "" || final.PayNetwork != "" || final.ExpiresAt != "" {
		t.Fatalf("final order payment fields = %+v, want omitted", final)
	}
}

func TestCardOrderValidationSavesNothing(t *testing.T) {
	resetState(t)

	tokens := mustRegisterAndLogin(t, "Ada Lovelace", "ada@example.com")
	token := tokens.AccessToken

	cases := []struct {
		name string
		body map[string]any
		want int
	}{
		{"zero amount", map[string]any{"amount_minor": 0}, http.StatusBadRequest},
		{"negative amount", map[string]any{"amount_minor": -100}, http.StatusBadRequest},
		{"missing amount", map[string]any{}, http.StatusBadRequest},
		{"wrong amount type", map[string]any{"amount_minor": "1000"}, http.StatusBadRequest},
		{"unknown card", map[string]any{"amount_minor": 500, "card_id": "vcard-does-not-exist"}, http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, _, resp := sendJSON(t, env.router, http.MethodPost, "/api/v1/cards/orders", tc.body, token)
			if status != tc.want {
				t.Fatalf("%s: status = %d, want %d; message = %q", tc.name, status, tc.want, resp.Message)
			}
			if resp.Success {
				t.Fatalf("%s: success = true, want false", tc.name)
			}
		})
	}

	if got := countRows(t, `SELECT COUNT(*) FROM card_orders`); got != 0 {
		t.Fatalf("card_orders rows after validation failures = %d, want 0", got)
	}
	if got := countRows(t, `SELECT COUNT(*) FROM virtual_cards`); got != 0 {
		t.Fatalf("virtual_cards rows after validation failures = %d, want 0", got)
	}
}

func TestProductionHasNoSandboxRoutesAndRefusesTestKey(t *testing.T) {
	resetState(t)

	tokens := mustRegisterAndLogin(t, "Ada Lovelace", "ada@example.com")
	token := tokens.AccessToken

	prodCfg := *env.cfg
	prodCfg.App.Env = config.ProdEnv
	prodCfg.Vibed = env.cfg.Vibed
	prodCfg.Vibed.APIKey = "vbd_live_integration_key"
	prodRouter, err := app.BuildRouter(&prodCfg, env.suite.Database.DB, env.suite.Redis.Redis)
	if err != nil {
		t.Fatalf("build production router: %v", err)
	}

	// Real card routes exist in production.
	status, _, resp := sendJSON(t, prodRouter, http.MethodGet, "/api/v1/cards/pricing", nil, token)
	if status != http.StatusOK {
		t.Fatalf("prod pricing: status = %d, want 200; message = %q", status, resp.Message)
	}

	// Sandbox simulation routes are not registered at all in production.
	sandboxRoutes := []struct {
		path string
		body any
	}{
		{"/api/v1/dev/cards/orders/cord-1/pay", nil},
		{"/api/v1/dev/cards/vcard-1/transactions", map[string]any{"amount_minor": 100}},
		{"/api/v1/dev/cards/vcard-1/activate", nil},
	}
	for _, route := range sandboxRoutes {
		status, _ := sendRawRequest(t, prodRouter, http.MethodPost, route.path, route.body, token)
		if status != http.StatusNotFound {
			t.Errorf("POST %s in production: status = %d, want 404", route.path, status)
		}
	}

	// A production config refuses a test key, and a test config refuses a live key.
	badProd := prodCfg
	badProd.Vibed.APIKey = "vbd_test_integration_key"
	if _, err := app.BuildRouter(&badProd, env.suite.Database.DB, env.suite.Redis.Redis); err == nil {
		t.Fatal("production router accepted a vbd_test_ key")
	}
	badDev := *env.cfg
	badDev.Vibed = env.cfg.Vibed
	badDev.Vibed.APIKey = "vbd_live_integration_key"
	if _, err := app.BuildRouter(&badDev, env.suite.Database.DB, env.suite.Redis.Redis); err == nil {
		t.Fatal("development router accepted a vbd_live_ key")
	}
}

func TestProviderTimeoutReturnsSanitized504(t *testing.T) {
	resetState(t)

	tokens := mustRegisterAndLogin(t, "Ada Lovelace", "ada@example.com")
	token := tokens.AccessToken

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(400 * time.Millisecond):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"error":{"code":"INTERNAL","message":"SECRET PROVIDER TEXT"}}`))
		}
	}))
	defer slow.Close()

	slowCfg := *env.cfg
	slowCfg.Vibed = env.cfg.Vibed
	slowCfg.Vibed.BaseURL = slow.URL
	slowCfg.Vibed.RequestTimeout = 40 * time.Millisecond
	slowRouter, err := app.BuildRouter(&slowCfg, env.suite.Database.DB, env.suite.Redis.Redis)
	if err != nil {
		t.Fatalf("build slow router: %v", err)
	}

	status, _, resp := sendJSON(t, slowRouter, http.MethodGet, "/api/v1/cards/pricing", nil, token)
	if status != http.StatusGatewayTimeout {
		t.Fatalf("pricing timeout: status = %d, want 504; message = %q", status, resp.Message)
	}
	if strings.Contains(resp.Message, "SECRET PROVIDER TEXT") {
		t.Fatalf("response leaked provider text: %q", resp.Message)
	}
	if resp.Message != "card provider timed out" {
		t.Errorf("timeout message = %q", resp.Message)
	}

	// A timed-out order is still saved (pending) with its idempotency key.
	status, _, resp = sendJSON(t, slowRouter, http.MethodPost, "/api/v1/cards/orders", map[string]any{"amount_minor": 1000}, token)
	if status != http.StatusGatewayTimeout {
		t.Fatalf("order timeout: status = %d, want 504; message = %q", status, resp.Message)
	}
	var saved struct {
		Status            string  `db:"status"`
		ProviderPaymentID *string `db:"provider_payment_id"`
		IdempotencyKey    string  `db:"idempotency_key"`
	}
	if err := env.suite.Database.DB.Conn().GetContext(
		context.Background(),
		&saved,
		`SELECT status, provider_payment_id, idempotency_key FROM card_orders LIMIT 1`,
	); err != nil {
		t.Fatalf("query timed-out order: %v", err)
	}
	if saved.Status != "pending" || saved.ProviderPaymentID != nil || saved.IdempotencyKey == "" {
		t.Fatalf("saved timed-out order = %+v, want pending with key and no provider id", saved)
	}
}

func TestRevealAndCodesAreRateLimited(t *testing.T) {
	resetState(t)

	tokens := mustRegisterAndLogin(t, "Ada Lovelace", "ada@example.com")
	token := tokens.AccessToken
	_, cardID := mustCreateFrozenCard(t, env.router, token)

	lowCfg := *env.cfg
	lowCfg.Vibed = env.cfg.Vibed
	lowCfg.RateLimit = env.cfg.RateLimit
	lowCfg.RateLimit.CardDetailsLimit = 2
	lowCfg.RateLimit.CardDetailsWindow = time.Minute
	lowRouter, err := app.BuildRouter(&lowCfg, env.suite.Database.DB, env.suite.Redis.Redis)
	if err != nil {
		t.Fatalf("build rate limit router: %v", err)
	}

	for i := 0; i < 2; i++ {
		status, _, resp := sendJSON(t, lowRouter, http.MethodPost, "/api/v1/cards/"+cardID+"/reveal", nil, token)
		if status != http.StatusOK {
			t.Fatalf("reveal attempt %d: status = %d, want 200; message = %q", i+1, status, resp.Message)
		}
	}
	status, header, resp := sendJSON(t, lowRouter, http.MethodPost, "/api/v1/cards/"+cardID+"/reveal", nil, token)
	if status != http.StatusTooManyRequests {
		t.Fatalf("reveal over limit: status = %d, want 429; message = %q", status, resp.Message)
	}
	if header.Get("Retry-After") == "" {
		t.Error("reveal over limit: missing Retry-After header")
	}

	for i := 0; i < 2; i++ {
		status, _, resp = sendJSON(t, lowRouter, http.MethodGet, "/api/v1/cards/"+cardID+"/codes", nil, token)
		if status != http.StatusOK {
			t.Fatalf("codes attempt %d: status = %d, want 200; message = %q", i+1, status, resp.Message)
		}
	}
	status, header, resp = sendJSON(t, lowRouter, http.MethodGet, "/api/v1/cards/"+cardID+"/codes", nil, token)
	if status != http.StatusTooManyRequests {
		t.Fatalf("codes over limit: status = %d, want 429; message = %q", status, resp.Message)
	}
	if header.Get("Retry-After") == "" {
		t.Error("codes over limit: missing Retry-After header")
	}
}
