package subscriptionout

import (
	"context"

	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

var ErrCardNotFound = customerrors.NewNotFoundError("card not found")

// CardChecker verifies that a card exists and belongs to the user.
type CardChecker interface {
	EnsureOwned(ctx context.Context, userID, cardID string) error
}
