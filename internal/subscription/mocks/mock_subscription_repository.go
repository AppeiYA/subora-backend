package subscriptionmocks

import (
	"context"

	"github.com/AppeiYA/subora-backend/internal/subscription/domain"
	subscriptionout "github.com/AppeiYA/subora-backend/internal/subscription/ports/out"
)

type MockSubscriptionRepository struct {
	SaveFunc         func(ctx context.Context, subscription *domain.Subscription) error
	ListByUserIDFunc func(ctx context.Context, userID string) ([]*domain.Subscription, error)
}

func NewMockSubscriptionRepository() *MockSubscriptionRepository {
	return &MockSubscriptionRepository{
		SaveFunc: func(ctx context.Context, subscription *domain.Subscription) error {
			return nil
		},
		ListByUserIDFunc: func(ctx context.Context, userID string) ([]*domain.Subscription, error) {
			return []*domain.Subscription{}, nil
		},
	}
}

func (m *MockSubscriptionRepository) Save(ctx context.Context, subscription *domain.Subscription) error {
	return m.SaveFunc(ctx, subscription)
}

func (m *MockSubscriptionRepository) ListByUserID(ctx context.Context, userID string) ([]*domain.Subscription, error) {
	return m.ListByUserIDFunc(ctx, userID)
}

var _ subscriptionout.SubscriptionRepository = (*MockSubscriptionRepository)(nil)
