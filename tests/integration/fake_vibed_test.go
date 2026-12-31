package integration_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"

	"github.com/AppeiYA/subora-backend/internal/card/adapters/out/fake"
	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

// fakeVibed is a small HTTP stand-in for the Vibed Cards API. Integration
// tests point VIBED_BASE_URL at it so the real Vibed client and the real card
// routes run end to end.
type fakeVibed struct {
	server *httptest.Server
	mu     sync.Mutex
	inner  *fake.CardProvider
}

func newFakeVibed() *fakeVibed {
	v := &fakeVibed{inner: fake.NewCardProvider()}
	v.server = httptest.NewServer(http.HandlerFunc(v.handle))
	return v
}

func (v *fakeVibed) Close() {
	if v != nil && v.server != nil {
		v.server.Close()
	}
}

func (v *fakeVibed) Reset() {
	v.mu.Lock()
	v.inner = fake.NewCardProvider()
	v.mu.Unlock()
}

func (v *fakeVibed) Provider() *fake.CardProvider {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.inner
}

func (v *fakeVibed) BaseURL() string {
	return v.server.URL + "/api/v1"
}

func (v *fakeVibed) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	path := strings.TrimPrefix(r.URL.Path, "/api/v1")
	provider := v.Provider()

	switch {
	case r.Method == http.MethodPost && path == "/payments":
		var body struct {
			Type      string      `json:"type"`
			CardID    string      `json:"card_id"`
			AmountUSD json.Number `json:"amount_usd"`
			ClientRef string      `json:"client_ref"`
			CardType  string      `json:"card_type"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeFakeError(w, customerrors.NewBadRequestError("bad json"))
			return
		}
		minor, err := shareddomain.ParseDecimalUSD(body.AmountUSD.String())
		if err != nil {
			writeFakeError(w, customerrors.NewBadRequestError("bad amount"))
			return
		}
		paymentType := body.Type
		if paymentType == "" {
			if body.CardID != "" {
				paymentType = "topup"
			} else {
				paymentType = "card"
			}
		}
		payment, err := provider.CreatePayment(r.Context(), cardout.CreatePaymentRequest{
			IdempotencyKey: r.Header.Get("Idempotency-Key"),
			ClientRef:      body.ClientRef,
			Type:           paymentType,
			AmountMinor:    minor,
			ProviderCardID: body.CardID,
		})
		if err != nil {
			writeFakeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":           payment.ProviderPaymentID,
			"object":       "payment",
			"status":       payment.Status,
			"purpose":      payment.Purpose,
			"card_id":      payment.ProviderCardID,
			"client_ref":   payment.ClientRef,
			"amount_usd":   json.Number(shareddomain.FormatDecimalUSD(payment.AmountMinor)),
			"price_usd":    json.Number(shareddomain.FormatDecimalUSD(payment.PriceMinor)),
			"pay_amount":   json.Number(shareddomain.FormatDecimalUSD(payment.PayAmountMinor)),
			"pay_currency": payment.PayCurrency,
			"pay_network":  payment.PayNetwork,
			"pay_address":  payment.PayAddress,
			"checkout_url": payment.CheckoutURL,
			"expires_at":   payment.ExpiresAt,
		})

	case r.Method == http.MethodGet && strings.HasPrefix(path, "/payments/"):
		id := strings.TrimPrefix(path, "/payments/")
		payment, err := provider.GetPayment(r.Context(), id)
		if err != nil {
			writeFakeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":           payment.ProviderPaymentID,
			"status":       payment.Status,
			"purpose":      payment.Purpose,
			"card_id":      payment.ProviderCardID,
			"client_ref":   payment.ClientRef,
			"amount_usd":   json.Number(shareddomain.FormatDecimalUSD(payment.AmountMinor)),
			"price_usd":    json.Number(shareddomain.FormatDecimalUSD(payment.PriceMinor)),
			"pay_amount":   json.Number(shareddomain.FormatDecimalUSD(payment.PayAmountMinor)),
			"pay_currency": payment.PayCurrency,
			"pay_network":  payment.PayNetwork,
			"pay_address":  payment.PayAddress,
			"checkout_url": payment.CheckoutURL,
			"expires_at":   payment.ExpiresAt,
		})

	case r.Method == http.MethodGet && path == "/pricing":
		pricing, err := provider.Pricing(r.Context())
		if err != nil {
			writeFakeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"online_card": map[string]any{
				"card_issue_usd":      json.Number(shareddomain.FormatDecimalUSD(pricing.OnlineCard.CardIssueMinor)),
				"topup_fee_percent":   json.Number(pricing.OnlineCard.TopupFeePercent),
				"topup_fixed_fee_usd": json.Number(shareddomain.FormatDecimalUSD(pricing.OnlineCard.TopupFixedFeeMinor)),
				"topup_min_usd":       json.Number(shareddomain.FormatDecimalUSD(pricing.OnlineCard.TopupMinMinor)),
			},
		})

	case strings.HasPrefix(path, "/cards/"):
		rest := strings.TrimPrefix(path, "/cards/")
		if idx := strings.Index(rest, "/"); idx >= 0 {
			cardID := rest[:idx]
			action := rest[idx+1:]
			switch {
			case action == "transactions" && r.Method == http.MethodGet:
				transactions, err := provider.ListTransactions(r.Context(), cardID)
				if err != nil {
					writeFakeError(w, err)
					return
				}
				items := make([]map[string]any, 0, len(transactions))
				for _, tx := range transactions {
					items = append(items, map[string]any{
						"id":             tx.ID,
						"description":    tx.Description,
						"amount_usd":     json.Number(shareddomain.FormatDecimalUSD(tx.AmountMinor)),
						"status":         tx.Status,
						"decline_reason": tx.DeclineReason,
						"date":           tx.Date,
					})
				}
				writeJSON(w, http.StatusOK, map[string]any{"data": items})
			case action == "codes" && r.Method == http.MethodGet:
				codes, err := provider.ListCodes(r.Context(), cardID)
				if err != nil {
					writeFakeError(w, err)
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"codes": codes.Codes, "wallet_code_status": codes.WalletCodeStatus})
			case action == "freeze" && r.Method == http.MethodPost:
				if err := provider.Freeze(r.Context(), cardID, r.Header.Get("Idempotency-Key")); err != nil {
					writeFakeError(w, err)
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"id": cardID, "status": "frozen"})
			case action == "unfreeze" && r.Method == http.MethodPost:
				if err := provider.Unfreeze(r.Context(), cardID, r.Header.Get("Idempotency-Key")); err != nil {
					writeFakeError(w, err)
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"id": cardID, "status": "active"})
			default:
				w.WriteHeader(http.StatusNotFound)
			}
			return
		}
		cardID := rest
		if r.URL.Query().Get("reveal") == "true" {
			revealed, err := provider.Reveal(r.Context(), cardID)
			if err != nil {
				writeFakeError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"id":              cardID,
				"number":          revealed.Number,
				"cvv":             revealed.CVV,
				"expiry":          revealed.Expiry,
				"billing_address": revealed.BillingAddress,
				"details_url":     revealed.DetailsURL,
			})
			return
		}
		card, err := provider.GetCard(r.Context(), cardID)
		if err != nil {
			writeFakeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":          card.ProviderCardID,
			"status":      card.Status,
			"frozen":      card.Frozen,
			"last4":       card.Last4,
			"balance_usd": json.Number(shareddomain.FormatDecimalUSD(card.BalanceMinor)),
		})

	case r.Method == http.MethodPost && strings.HasPrefix(path, "/sandbox/payments/") && strings.HasSuffix(path, "/pay"):
		rest := strings.TrimPrefix(path, "/sandbox/payments/")
		paymentID := strings.TrimSuffix(rest, "/pay")
		if err := provider.PayPayment(r.Context(), paymentID, r.Header.Get("Idempotency-Key")); err != nil {
			writeFakeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})

	case r.Method == http.MethodPost && strings.HasPrefix(path, "/sandbox/cards/") && strings.HasSuffix(path, "/activate"):
		rest := strings.TrimPrefix(path, "/sandbox/cards/")
		cardID := strings.TrimSuffix(rest, "/activate")
		if err := provider.ActivateCard(r.Context(), cardID, r.Header.Get("Idempotency-Key")); err != nil {
			writeFakeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})

	case r.Method == http.MethodPost && strings.HasPrefix(path, "/sandbox/cards/") && strings.HasSuffix(path, "/transactions"):
		rest := strings.TrimPrefix(path, "/sandbox/cards/")
		cardID := strings.TrimSuffix(rest, "/transactions")
		var body struct {
			AmountUSD json.Number `json:"amount_usd"`
			Merchant  string      `json:"merchant"`
			Outcome   string      `json:"outcome"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeFakeError(w, customerrors.NewBadRequestError("bad json"))
			return
		}
		minor, err := shareddomain.ParseDecimalUSD(body.AmountUSD.String())
		if err != nil {
			writeFakeError(w, customerrors.NewBadRequestError("bad amount"))
			return
		}
		result, err := provider.CreateTransaction(r.Context(), cardout.SandboxTransactionRequest{
			IdempotencyKey: r.Header.Get("Idempotency-Key"),
			ProviderCardID: cardID,
			AmountMinor:    minor,
			Merchant:       body.Merchant,
			Outcome:        body.Outcome,
		})
		if err != nil {
			writeFakeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"card_id": cardID,
			"transaction": map[string]any{
				"id":             result.ID,
				"status":         result.Status,
				"decline_reason": result.DeclineReason,
			},
			"livemode": false,
		})

	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeFakeError(w http.ResponseWriter, err error) {
	var customErr *customerrors.CustomError
	if errors.As(err, &customErr) {
		status := customErr.Code
		if status < 400 || status > 599 {
			status = http.StatusInternalServerError
		}
		writeJSON(w, status, map[string]any{"error": map[string]any{"code": "", "message": customErr.Message}})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]any{"error": map[string]any{"code": "INTERNAL", "message": "internal"}})
}
