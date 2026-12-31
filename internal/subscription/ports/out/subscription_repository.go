package subscriptionout

import (
	"context"

	"github.com/AppeiYA/subora-backend/internal/subscription/domain"
)

// SubscriptionRepository stores subscriptions. Every method is scoped by user
// ID so one user can never read or write another user's records.
type SubscriptionRepository interface {
	Save(ctx context.Context, subscription *domain.Subscription) error
	GetByID(ctx context.Context, userID, id string) (*domain.Subscription, error)
	ListByUserID(ctx context.Context, userID string) ([]*domain.Subscription, error)
	UpdateCardID(ctx context.Context, subscription *domain.Subscription) error
}
