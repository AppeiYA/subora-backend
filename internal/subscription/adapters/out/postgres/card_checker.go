package subscriptionpostgres

import (
	"context"

	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/db"
	subscriptionout "github.com/AppeiYA/subora-backend/internal/subscription/ports/out"
)

// CardChecker verifies that a virtual card belongs to a user without importing
// the card module. It implements the subscription CardChecker outbound port.
type CardChecker struct {
	repository db.Repository
}

func NewCardChecker(repository db.Repository) *CardChecker {
	return &CardChecker{repository: repository}
}

var _ subscriptionout.CardChecker = (*CardChecker)(nil)

func (c *CardChecker) EnsureOwned(ctx context.Context, userID, cardID string) error {
	var count int
	err := c.repository.Executor(ctx).GetContext(
		ctx,
		&count,
		`SELECT COUNT(*) FROM virtual_cards WHERE id = $1 AND user_id = $2`,
		cardID,
		userID,
	)
	if err != nil {
		return err
	}
	if count == 0 {
		return subscriptionout.ErrCardNotFound
	}
	return nil
}
