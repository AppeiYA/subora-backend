package subscriptionpostgres

import (
	"context"

	"github.com/AppeiYA/subora-backend/internal/subscription/adapters/out/postgres/models"
	"github.com/AppeiYA/subora-backend/internal/subscription/domain"
)

const updateSubscriptionCardQuery = `
	UPDATE subscriptions
	SET card_id = :card_id, updated_at = :updated_at
	WHERE id = :id AND user_id = :user_id
`

// UpdateCardID stores the subscription's attached card. It is scoped by user
// ID so one user can never change another user's subscription.
func (r *SubscriptionRepository) UpdateCardID(ctx context.Context, subscription *domain.Subscription) error {
	result, err := r.repository.Executor(ctx).NamedExecContext(ctx, updateSubscriptionCardQuery, models.FromDomain(subscription))
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return domain.ErrSubscriptionNotFound
	}
	return nil
}
