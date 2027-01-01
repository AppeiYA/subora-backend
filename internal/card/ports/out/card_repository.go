package cardout

import (
	"context"

	"github.com/AppeiYA/subora-backend/internal/card/domain"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

// Storage failures are defined as CustomError values with generic messages so
// response.ErrorFrom returns a clean 500 without ever exposing SQL, schema or
// connection details. The specific cause is logged server-side by the adapter.
var (
	// ErrCardLookupFailed is returned when reading cards from storage fails
	// for a reason other than the card not existing (for example a database
	// error or a missing column because a migration has not been applied).
	ErrCardLookupFailed = customerrors.NewInternalServerError("internal server error")

	// ErrCardSyncFailed is returned when saving or updating a card in storage
	// fails, including when the fail-marking write after a provider 404 fails.
	ErrCardSyncFailed = customerrors.NewInternalServerError("internal server error")

	// ErrStoredCardInvalid is returned when a stored card record is corrupt or
	// incomplete (for example an empty provider_card_id or invalid stored
	// status/last4) or a repository returns no card without an error.
	ErrStoredCardInvalid = customerrors.NewInternalServerError("internal server error")
)

// CardRepository persists virtual card records. Every user-facing read and
// write is scoped by user ID.
type CardRepository interface {
	Save(ctx context.Context, card *domain.VirtualCard) error
	Update(ctx context.Context, card *domain.VirtualCard) error
	GetByID(ctx context.Context, userID, id string) (*domain.VirtualCard, error)
	GetByProviderCardID(ctx context.Context, providerCardID string) (*domain.VirtualCard, error)
	ListByUserID(ctx context.Context, userID string) ([]*domain.VirtualCard, error)
}
