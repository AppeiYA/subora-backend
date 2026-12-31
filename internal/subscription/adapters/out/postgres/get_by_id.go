package subscriptionpostgres

import (
	"context"

	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/db"
	"github.com/AppeiYA/subora-backend/internal/subscription/adapters/out/postgres/models"
	"github.com/AppeiYA/subora-backend/internal/subscription/domain"
)

const getSubscriptionByIDQuery = `
	SELECT id, user_id, name, amount_minor, currency, billing_cycle,
	       next_billing_date, is_trial, status, card_id, created_at, updated_at
	FROM subscriptions
	WHERE id = $1 AND user_id = $2
`

// GetByID returns a subscription owned by userID.
func (r *SubscriptionRepository) GetByID(ctx context.Context, userID, id string) (*domain.Subscription, error) {
	var row models.SubscriptionModel
	if err := r.repository.Executor(ctx).GetContext(ctx, &row, getSubscriptionByIDQuery, id, userID); err != nil {
		if db.IsNotFound(err) {
			return nil, domain.ErrSubscriptionNotFound
		}
		return nil, err
	}
	return row.ToDomain()
}
