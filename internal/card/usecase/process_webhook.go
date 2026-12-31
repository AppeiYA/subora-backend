package usecase

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/AppeiYA/subora-backend/internal/card/domain"
	cardin "github.com/AppeiYA/subora-backend/internal/card/ports/in"
	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

const webhookProvider = "vibed"

var (
	ErrInvalidWebhookSignature = customerrors.NewUnauthorizedError("invalid webhook signature")
	ErrInvalidWebhookPayload   = customerrors.NewBadRequestError("invalid webhook payload")
	ErrLiveWebhookRequired     = customerrors.NewBadRequestError("live webhook expected")
)

type ProcessWebhookUsecase struct {
	provider cardout.CardProvider
	orders   cardout.CardOrderRepository
	payments *PaymentService
	events   cardout.WebhookEventRepository
	secret   []byte
	live     bool
}

func NewProcessWebhookUsecase(
	provider cardout.CardProvider,
	orders cardout.CardOrderRepository,
	payments *PaymentService,
	events cardout.WebhookEventRepository,
	secret string,
	live bool,
) *ProcessWebhookUsecase {
	return &ProcessWebhookUsecase{
		provider: provider,
		orders:   orders,
		payments: payments,
		events:   events,
		secret:   []byte(secret),
		live:     live,
	}
}

type webhookEvent struct {
	ID       string          `json:"id"`
	Type     string          `json:"type"`
	Livemode *bool           `json:"livemode"`
	Data     json.RawMessage `json:"data"`
}

// Execute verifies the signature over the raw body before any parsing. An
// event is marked processed only after its work succeeds, so failures can be
// retried by the provider.
func (u *ProcessWebhookUsecase) Execute(ctx context.Context, req cardin.ProcessWebhookRequest) error {
	if !verifySignature(u.secret, req.RawBody, req.Signature) {
		return ErrInvalidWebhookSignature
	}

	var event webhookEvent
	if err := json.Unmarshal(req.RawBody, &event); err != nil {
		return ErrInvalidWebhookPayload
	}
	if strings.TrimSpace(event.ID) == "" || strings.TrimSpace(event.Type) == "" {
		return ErrInvalidWebhookPayload
	}
	if u.live && (event.Livemode == nil || !*event.Livemode) {
		return ErrLiveWebhookRequired
	}

	processed, err := u.events.Claim(ctx, webhookProvider, event.ID)
	if err != nil {
		return err
	}
	if processed {
		return nil
	}

	if err := u.dispatch(ctx, event); err != nil {
		return err
	}
	return u.events.MarkProcessed(ctx, webhookProvider, event.ID)
}

func verifySignature(secret, body []byte, signature string) bool {
	signature = strings.TrimSpace(signature)
	if len(secret) == 0 || signature == "" {
		return false
	}
	provided, err := hex.DecodeString(signature)
	if err != nil || len(provided) == 0 {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write(body)
	expected := mac.Sum(nil)
	return hmac.Equal(expected, provided)
}

func (u *ProcessWebhookUsecase) dispatch(ctx context.Context, event webhookEvent) error {
	switch event.Type {
	case "payment.completed":
		paymentID := extractPaymentID(event.Data, true)
		if paymentID == "" {
			return ErrInvalidWebhookPayload
		}
		// Confirm with GetPayment before creating or loading anything.
		confirmed, err := u.provider.GetPayment(ctx, paymentID)
		if err != nil {
			return err
		}
		if confirmed.Status != domain.OrderCompleted.Value() {
			return customerrors.NewRetryAfterError("payment is not completed yet", http.StatusServiceUnavailable, 5)
		}
		order, err := u.orders.GetByProviderPaymentID(ctx, paymentID)
		if err != nil {
			if errors.Is(err, domain.ErrOrderNotFound) {
				return nil
			}
			return err
		}
		return u.payments.ApplyPayment(ctx, order, confirmed)

	case "payment.failed", "payment.expired", "payment.underpaid":
		paymentID := extractPaymentID(event.Data, true)
		if paymentID == "" {
			return nil
		}
		order, err := u.orders.GetByProviderPaymentID(ctx, paymentID)
		if err != nil {
			if errors.Is(err, domain.ErrOrderNotFound) {
				return nil
			}
			return err
		}
		status := domain.OrderFailed
		switch event.Type {
		case "payment.expired":
			status = domain.OrderExpired
		case "payment.underpaid":
			status = domain.OrderUnderpaid
		}
		return u.payments.ApplyPayment(ctx, order, &cardout.ProviderPayment{
			ProviderPaymentID: paymentID,
			Status:            status.Value(),
			Purpose:           order.Purpose().Value(),
		})

	case "card.failed":
		return u.payments.CancelCardByProviderID(ctx, extractCardID(event.Data))

	case "topup.completed", "topup.failed":
		// Customer top-ups normally arrive as payment.* events. If a topup
		// event carries a payment ID, reconcile that order too.
		paymentID := extractPaymentID(event.Data, false)
		if paymentID == "" {
			return nil
		}
		order, err := u.orders.GetByProviderPaymentID(ctx, paymentID)
		if err != nil {
			if errors.Is(err, domain.ErrOrderNotFound) {
				return nil
			}
			return err
		}
		status := domain.OrderCompleted
		if event.Type == "topup.failed" {
			status = domain.OrderFailed
		}
		return u.payments.ApplyPayment(ctx, order, &cardout.ProviderPayment{
			ProviderPaymentID: paymentID,
			Status:            status.Value(),
			Purpose:           order.Purpose().Value(),
			ProviderCardID:    extractCardID(event.Data),
		})

	case "card.issued", "card.transaction", "card.otp", "balance.low", "test.ping":
		// card.otp carries a one-time code. Do not parse, store or log it.
		return nil

	default:
		return nil
	}
}

type webhookData struct {
	Payment *struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	} `json:"payment"`
	PaymentID string `json:"payment_id"`
	ID        string `json:"id"`
	CardID    string `json:"card_id"`
}

func extractPaymentID(data json.RawMessage, allowTopLevelID bool) string {
	var parsed webhookData
	_ = json.Unmarshal(data, &parsed)
	if parsed.Payment != nil && strings.TrimSpace(parsed.Payment.ID) != "" {
		return strings.TrimSpace(parsed.Payment.ID)
	}
	if strings.TrimSpace(parsed.PaymentID) != "" {
		return strings.TrimSpace(parsed.PaymentID)
	}
	if allowTopLevelID {
		return strings.TrimSpace(parsed.ID)
	}
	return ""
}

func extractCardID(data json.RawMessage) string {
	var parsed webhookData
	_ = json.Unmarshal(data, &parsed)
	return strings.TrimSpace(parsed.CardID)
}
