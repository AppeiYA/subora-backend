package subscriptionpostgres

import (
	"context"

	"github.com/AppeiYA/subora-backend/internal/subscription/adapters/out/postgres/models"
	"github.com/AppeiYA/subora-backend/internal/subscription/domain"
)

var listSubscriptionsByUserIDQuery = `
	SELECT id, user_id, name, amount_minor, currency, billing_cycle,
	       next_billing_date, is_trial, status, card_id, created_at, updated_at
	FROM subscriptions
	WHERE user_id = $1
	ORDER BY created_at DESC, id DESC
`

// ListByUserID returns only the subscriptions owned by userID.
func (r *SubscriptionRepository) ListByUserID(ctx context.Context, userID string) ([]*domain.Subscription, error) {
	var rows []models.SubscriptionModel
	if err := r.repository.Executor(ctx).SelectContext(ctx, &rows, listSubscriptionsByUserIDQuery, userID); err != nil {
		return nil, err
	}

	subscriptions := make([]*domain.Subscription, 0, len(rows))
	for _, row := range rows {
		subscription, err := row.ToDomain()
		if err != nil {
			return nil, err
		}
		subscriptions = append(subscriptions, subscription)
	}

	return subscriptions, nil
}
