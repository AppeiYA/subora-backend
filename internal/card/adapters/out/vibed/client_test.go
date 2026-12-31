package vibed

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

func testClient(t *testing.T, handler http.HandlerFunc, timeout time.Duration) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return NewClient(server.URL, "vbd_test_unit", timeout)
}

func assertCustomError(t *testing.T, err error, status, retryAfter int) *customerrors.CustomError {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	var customErr *customerrors.CustomError
	if !errors.As(err, &customErr) {
		t.Fatalf("error %v (%T) is not a CustomError", err, err)
	}
	if customErr.Code != status {
		t.Fatalf("error code = %d, want %d (message %q)", customErr.Code, status, customErr.Message)
	}
	if customErr.RetryAfterSeconds != retryAfter {
		t.Fatalf("RetryAfterSeconds = %d, want %d", customErr.RetryAfterSeconds, retryAfter)
	}
	return customErr
}

func TestCreatePaymentUsesIdempotencyKeyAndExactAmount(t *testing.T) {
	t.Parallel()

	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/payments" {
			t.Errorf("request = %s %s, want POST /payments", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer vbd_test_unit" {
			t.Errorf("Authorization = %q", got)
		}
		if got := r.Header.Get("Idempotency-Key"); got != "order-key-1" {
			t.Errorf("Idempotency-Key = %q, want order-key-1", got)
		}
		var body map[string]any
		dec := json.NewDecoder(r.Body)
		dec.UseNumber()
		if err := dec.Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if got, _ := body["amount_usd"].(json.Number); got.String() != "10.05" {
			t.Errorf("amount_usd = %v, want json number 10.05", body["amount_usd"])
		}
		if body["type"] != "card" || body["card_type"] != "online" || body["client_ref"] != "usr-1" {
			t.Errorf("unexpected body: %v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"pay_1","status":"waiting","purpose":"card","amount_usd":10.05,"price_usd":20.10,"pay_amount":20.15,"pay_currency":"USDC","pay_network":"solana","pay_address":"addr1","checkout_url":"https://vibed.cards/pay/pay_1","expires_at":"2027-01-01T00:00:00Z"}`)
	}, time.Second)

	payment, err := client.CreatePayment(context.Background(), cardout.CreatePaymentRequest{
		IdempotencyKey: "order-key-1",
		ClientRef:      "usr-1",
		Type:           "card",
		AmountMinor:    1005,
	})
	if err != nil {
		t.Fatalf("CreatePayment: %v", err)
	}
	if payment.ProviderPaymentID != "pay_1" || payment.Status != "waiting" {
		t.Errorf("payment = %+v", payment)
	}
	if payment.AmountMinor != 1005 || payment.PriceMinor != 2010 || payment.PayAmountMinor != 2015 {
		t.Errorf("amounts = %d/%d/%d, want 1005/2010/2015", payment.AmountMinor, payment.PriceMinor, payment.PayAmountMinor)
	}
	if payment.CheckoutURL != "https://vibed.cards/pay/pay_1" || payment.PayAddress != "addr1" || payment.PayCurrency != "USDC" {
		t.Errorf("payment fields = %+v", payment)
	}
}

func TestCreatePaymentRequiresIdempotencyKey(t *testing.T) {
	t.Parallel()

	called := false
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
	}, time.Second)
	_, err := client.CreatePayment(context.Background(), cardout.CreatePaymentRequest{Type: "card", AmountMinor: 500})
	if err == nil {
		t.Fatal("expected error without idempotency key")
	}
	if called {
		t.Fatal("provider must not be called without an idempotency key")
	}
}

func TestGetCardRevealTransactionsCodesAndPricing(t *testing.T) {
	t.Parallel()

	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/cards/card_1":
			if r.URL.Query().Get("reveal") == "true" {
				_, _ = io.WriteString(w, `{"id":"card_1","status":"active","number":"4242424242424242","cvv":"123","expiry":"12/29","billing_address":"1 Test St"}`)
				return
			}
			_, _ = io.WriteString(w, `{"id":"card_1","status":"active","last4":"4242","balance_usd":50.25,"frozen":false}`)
		case "/cards/card_1/transactions":
			_, _ = io.WriteString(w, `{"data":[{"id":"tx_1","description":"AMAZON","amount_usd":-12.5,"status":"success","decline_reason":null,"date":"2027-01-01T00:00:00Z"}]}`)
		case "/cards/card_1/codes":
			_, _ = io.WriteString(w, `{"codes":[{"code":"482913","kind":"payment_3ds","received_at":"2027-01-01T00:00:00Z"}],"wallet_code_status":"none"}`)
		case "/pricing":
			_, _ = io.WriteString(w, `{"card_issue_usd":20.1,"topup_fee_percent":3,"topup_fixed_fee_usd":0,"online_card":{"card_issue_usd":10.05,"topup_fee_percent":3.8,"topup_fixed_fee_usd":0.1,"topup_min_usd":5}}`)
		case "/cards/card_1/freeze", "/cards/card_1/unfreeze":
			if r.Method != http.MethodPost || r.Header.Get("Idempotency-Key") == "" {
				t.Errorf("%s must be POST with an Idempotency-Key", r.URL.Path)
			}
			_, _ = io.WriteString(w, `{"id":"card_1","status":"frozen"}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, time.Second)

	ctx := context.Background()
	card, err := client.GetCard(ctx, "card_1")
	if err != nil {
		t.Fatalf("GetCard: %v", err)
	}
	if card.Status != "active" || card.Last4 != "4242" || card.BalanceMinor != 5025 {
		t.Errorf("card = %+v", card)
	}

	revealed, err := client.Reveal(ctx, "card_1")
	if err != nil {
		t.Fatalf("Reveal: %v", err)
	}
	if revealed.Number != "4242424242424242" || revealed.CVV != "123" || revealed.Expiry != "12/29" || revealed.BillingAddress != "1 Test St" {
		t.Errorf("revealed = %+v", revealed)
	}

	transactions, err := client.ListTransactions(ctx, "card_1")
	if err != nil {
		t.Fatalf("ListTransactions: %v", err)
	}
	if len(transactions) != 1 || transactions[0].AmountMinor != -1250 {
		t.Errorf("transactions = %+v, want one with -1250", transactions)
	}

	codes, err := client.ListCodes(ctx, "card_1")
	if err != nil {
		t.Fatalf("ListCodes: %v", err)
	}
	if len(codes.Codes) != 1 || codes.Codes[0].Code != "482913" || codes.Codes[0].Kind != "payment_3ds" {
		t.Errorf("codes = %+v", codes)
	}

	pricing, err := client.Pricing(ctx)
	if err != nil {
		t.Fatalf("Pricing: %v", err)
	}
	if pricing.OnlineCard.CardIssueMinor != 1005 ||
		pricing.OnlineCard.TopupFeePercent != "3.8" ||
		pricing.OnlineCard.TopupFixedFeeMinor != 10 ||
		pricing.OnlineCard.TopupMinMinor != 500 {
		t.Errorf("pricing = %+v", pricing.OnlineCard)
	}

	if err := client.Freeze(ctx, "card_1", "freeze-key"); err != nil {
		t.Fatalf("Freeze: %v", err)
	}
	if err := client.Unfreeze(ctx, "card_1", "unfreeze-key"); err != nil {
		t.Fatalf("Unfreeze: %v", err)
	}
}

func TestProviderErrorMapping(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		status     int
		retryAfter string
		body       string
		wantStatus int
		wantRetry  int
		wantText   string
		notText    string
	}{
		{"400 bad amount", http.StatusBadRequest, "", `{"error":{"code":"BAD_AMOUNT","message":"raw"}}`, 400, 0, "below the card minimum", "raw"},
		{"402", http.StatusPaymentRequired, "", `{"error":{"code":"INSUFFICIENT_BALANCE","message":"raw balance text"}}`, 402, 0, "balance", "raw balance text"},
		{"409 not active", http.StatusConflict, "", `{"error":{"code":"CARD_NOT_ACTIVE","message":"raw"}}`, 409, 0, "not active yet", "raw"},
		{"409 not ready", http.StatusConflict, "", `{"error":{"code":"CARD_NOT_READY","message":"raw"}}`, 409, 0, "not ready", "raw"},
		{"409 other", http.StatusConflict, "", `{"error":{"code":"CARD_RETIRED","message":"raw"}}`, 409, 0, "conflicts", "raw"},
		{"429 with retry-after", http.StatusTooManyRequests, "7", `{"error":{"code":"RATE_LIMITED","message":"raw"}}`, 429, 7, "rate limit", "raw"},
		{"503 with retry-after", http.StatusServiceUnavailable, "3", `{"error":{"code":"PROVIDER_BUSY","message":"raw"}}`, 503, 3, "busy", "raw"},
		{"503 no retry-after", http.StatusServiceUnavailable, "", `{"error":{"code":"UNAVAILABLE","message":"raw"}}`, 503, 0, "busy", "raw"},
		{"500 hides provider text", http.StatusInternalServerError, "", `{"error":{"code":"INTERNAL","message":"SECRET PROVIDER DETAIL"}}`, 503, 0, "unavailable", "SECRET PROVIDER DETAIL"},
		{"404 payment", http.StatusNotFound, "", `{"error":{"code":"PAYMENT_NOT_FOUND","message":"raw"}}`, 404, 0, "payment not found", "raw"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				if tc.retryAfter != "" {
					w.Header().Set("Retry-After", tc.retryAfter)
				}
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}, time.Second)

			_, err := client.GetPayment(context.Background(), "pay_1")
			customErr := assertCustomError(t, err, tc.wantStatus, tc.wantRetry)
			if !strings.Contains(customErr.Message, tc.wantText) {
				t.Errorf("message = %q, want it to contain %q", customErr.Message, tc.wantText)
			}
			if tc.notText != "" && strings.Contains(customErr.Message, tc.notText) {
				t.Errorf("message leaks provider text: %q", customErr.Message)
			}
		})
	}
}

func TestProviderTimeoutMapsToTimeoutError(t *testing.T) {
	t.Parallel()

	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(500 * time.Millisecond):
		}
	}, 30*time.Millisecond)

	_, err := client.CreatePayment(context.Background(), cardout.CreatePaymentRequest{
		IdempotencyKey: "k",
		ClientRef:      "usr-1",
		Type:           "card",
		AmountMinor:    500,
	})
	if !errors.Is(err, cardout.ErrProviderTimeout) {
		t.Fatalf("error = %v, want ErrProviderTimeout", err)
	}
}

func TestSandboxCalls(t *testing.T) {
	t.Parallel()

	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Idempotency-Key") == "" {
			t.Errorf("%s %s missing Idempotency-Key", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/sandbox/payments/pay_1/pay", "/sandbox/cards/card_1/activate":
			if r.Method != http.MethodPost {
				t.Errorf("%s must be POST", r.URL.Path)
			}
			_, _ = io.WriteString(w, `{"ok":true}`)
		case "/sandbox/cards/card_1/transactions":
			var body map[string]any
			dec := json.NewDecoder(r.Body)
			dec.UseNumber()
			if err := dec.Decode(&body); err != nil {
				t.Errorf("decode body: %v", err)
			}
			if got, _ := body["amount_usd"].(json.Number); got.String() != "12.50" {
				t.Errorf("amount_usd = %v, want json number 12.50", body["amount_usd"])
			}
			if body["merchant"] != "AMAZON" || body["outcome"] != "approved" {
				t.Errorf("body = %v", body)
			}
			_, _ = io.WriteString(w, `{"card_id":"card_1","transaction":{"id":"tx_1","status":"declined","decline_reason":"card_frozen"},"balance_usd":10,"livemode":false}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, time.Second)

	ctx := context.Background()
	if err := client.PayPayment(ctx, "pay_1", "sandbox-pay-1"); err != nil {
		t.Fatalf("PayPayment: %v", err)
	}
	result, err := client.CreateTransaction(ctx, cardout.SandboxTransactionRequest{
		IdempotencyKey: "tx-key",
		ProviderCardID: "card_1",
		AmountMinor:    1250,
		Merchant:       "AMAZON",
		Outcome:        "approved",
	})
	if err != nil {
		t.Fatalf("CreateTransaction: %v", err)
	}
	if result.Status != "declined" || result.DeclineReason == nil || *result.DeclineReason != "card_frozen" {
		t.Errorf("result = %+v", result)
	}
	if err := client.ActivateCard(ctx, "card_1", "activate-1"); err != nil {
		t.Fatalf("ActivateCard: %v", err)
	}
}
