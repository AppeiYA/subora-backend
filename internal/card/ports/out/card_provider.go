package cardout

import (
	"context"

	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

var (
	// ErrProviderCardNotFound is returned when the provider has no card for
	// the given identifier.
	ErrProviderCardNotFound = customerrors.NewNotFoundError("card not found")

	// ErrProviderUnavailable is returned when the provider cannot be reached
	// or answers unexpectedly.
	ErrProviderUnavailable = customerrors.NewInternalServerError("card provider unavailable")
)

// IssueCardRequest carries only references. Card numbers, CVVs and one-time
// codes are never part of this contract.
type IssueCardRequest struct {
	UserID         string
	SubscriptionID string
}

// ProviderCard is the provider's view of a card. It deliberately has no card
// number, CVV or one-time code fields.
type ProviderCard struct {
	ProviderCardID string
	Status         string
	BalanceMinor   int64
	Currency       string
}

// CardProvider is the outbound port to the card provider (Vibed Cards API).
// The real client is not implemented yet; see adapters/out/fake for the
// in-memory implementation used by the scaffold.
type CardProvider interface {
	Issue(ctx context.Context, req IssueCardRequest) (*ProviderCard, error)
	TopUp(ctx context.Context, providerCardID string, amount shareddomain.Money) error
	Freeze(ctx context.Context, providerCardID string) error
	Unfreeze(ctx context.Context, providerCardID string) error
	Get(ctx context.Context, providerCardID string) (*ProviderCard, error)
}
