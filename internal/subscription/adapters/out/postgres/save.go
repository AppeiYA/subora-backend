package subscriptionpostgres

import (
	"context"

	"github.com/AppeiYA/subora-backend/internal/subscription/adapters/out/postgres/models"
	"github.com/AppeiYA/subora-backend/internal/subscription/domain"
)

var saveSubscriptionQuery = `
	INSERT INTO subscriptions (
		id, user_id, name, amount_minor, currency, billing_cycle,
		next_billing_date, is_trial, status, card_id, created_at, updated_at
	)
	VALUES (
		:id, :user_id, :name, :amount_minor, :currency, :billing_cycle,
		:next_billing_date, :is_trial, :status, :card_id, :created_at, :updated_at
	)
`

func (r *SubscriptionRepository) Save(ctx context.Context, subscription *domain.Subscription) error {
	_, err := r.repository.Executor(ctx).NamedExecContext(ctx, saveSubscriptionQuery, models.FromDomain(subscription))
	return err
}
