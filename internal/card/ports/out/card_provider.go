package cardout

import (
	"context"
	"net/http"

	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

var (
	// ErrProviderCardNotFound is returned when the provider has no card for
	// the given identifier.
	ErrProviderCardNotFound = customerrors.NewNotFoundError("card not found")

	// ErrProviderUnavailable is returned when the provider cannot be reached.
	ErrProviderUnavailable = customerrors.NewCustomError("card provider unavailable", http.StatusServiceUnavailable)

	// ErrProviderTimeout is returned when a provider call times out.
	ErrProviderTimeout = customerrors.NewCustomError("card provider timed out", http.StatusGatewayTimeout)

	// ErrProviderInsufficientBalance is returned when the provider API balance
	// is too low (HTTP 402).
	ErrProviderInsufficientBalance = customerrors.NewCustomError("card provider balance is too low", http.StatusPaymentRequired)

	// ErrProviderCardNotActive is returned when the card is not switched on yet.
	ErrProviderCardNotActive = customerrors.NewConflictError("card is not active yet")

	// ErrProviderCardNotReady is returned when the card is still issuing,
	// closed or failed.
	ErrProviderCardNotReady = customerrors.NewConflictError("card is not ready")

	// ErrProviderConflict is a generic sanitized conflict from the provider.
	ErrProviderConflict = customerrors.NewConflictError("card request conflicts with the current card state")

	// ErrProviderRateLimited is the default rate-limit error without a wait.
	ErrProviderRateLimited = customerrors.NewCustomError("card provider rate limit reached", http.StatusTooManyRequests)

	// ErrProviderBusy is the default busy error without a wait.
	ErrProviderBusy = customerrors.NewCustomError("card provider is busy, try again later", http.StatusServiceUnavailable)

	// ErrProviderInvalidResponse is returned when the provider answers a card
	// request with a malformed or inconsistent payload (missing or wrong card
	// ID, unknown status, invalid last4 or malformed balance). The message is
	// static and safe to return to clients.
	ErrProviderInvalidResponse = customerrors.NewCustomError("invalid card provider response", http.StatusBadGateway)
)

// OnlinePricing is the provider price list for online cards, in int64 cents.
// TopupFeePercent stays a decimal string and is never a float.
type OnlinePricing struct {
	CardIssueMinor     int64
	TopupFeePercent    string
	TopupFixedFeeMinor int64
	TopupMinMinor      int64
}

type Pricing struct {
	OnlineCard OnlinePricing
}

// CreatePaymentRequest is a Vibed customer payment (POST /payments). Amount is
// the amount that goes on the card in cents.
type CreatePaymentRequest struct {
	IdempotencyKey string
	ClientRef      string
	Type           string // "card" or "topup"
	AmountMinor    int64
	ProviderCardID string // topup only
	Email          string
	Name           string
}

// ProviderPayment is the provider's normalized view of a customer payment.
// Status is one of pending, waiting, paid, processing, completed, failed,
// expired or underpaid.
type ProviderPayment struct {
	ProviderPaymentID string
	Status            string
	Purpose           string
	ProviderCardID    string
	ClientRef         string
	AmountMinor       int64
	PriceMinor        int64
	PayAmountMinor    int64
	PayCurrency       string
	PayNetwork        string
	PayAddress        string
	CheckoutURL       string
	ExpiresAt         string
}

// ProviderCard is the provider's view of a card. Status is normalized to one
// of pending, active, frozen, failed or closed. It has no card number, CVV or
// one-time code fields.
type ProviderCard struct {
	ProviderCardID string
	Status         string
	Frozen         bool
	Last4          string
	BalanceMinor   int64
	Currency       string
}

// RevealedCard carries card details for the owner only. DetailsURL is set
// instead of number/CVV/expiry/billing address for provider-hosted reveal
// pages. Never store or log this value.
type RevealedCard struct {
	Number         string
	CVV            string
	Expiry         string
	BillingAddress string
	DetailsURL     string
}

// Transaction is a card transaction. AmountMinor can be negative (purchases).
type Transaction struct {
	ID            string
	Description   string
	AmountMinor   int64
	Status        string
	DeclineReason *string
	Date          string
}

// VerificationCode is a one-time verification code. Never store or log it.
type VerificationCode struct {
	Code       string
	Kind       string
	ReceivedAt string
}

type CodesResult struct {
	Codes            []VerificationCode
	WalletCodeStatus string
}

// CardProvider is the outbound port to the Vibed Cards API.
type CardProvider interface {
	Pricing(ctx context.Context) (*Pricing, error)
	CreatePayment(ctx context.Context, req CreatePaymentRequest) (*ProviderPayment, error)
	GetPayment(ctx context.Context, providerPaymentID string) (*ProviderPayment, error)
	GetCard(ctx context.Context, providerCardID string) (*ProviderCard, error)
	Reveal(ctx context.Context, providerCardID string) (*RevealedCard, error)
	Freeze(ctx context.Context, providerCardID, idempotencyKey string) error
	Unfreeze(ctx context.Context, providerCardID, idempotencyKey string) error
	ListTransactions(ctx context.Context, providerCardID string) ([]Transaction, error)
	ListCodes(ctx context.Context, providerCardID string) (*CodesResult, error)
}
