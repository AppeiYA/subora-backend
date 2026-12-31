package subscriptionmocks

import (
	"context"

	"github.com/AppeiYA/subora-backend/internal/subscription/domain"
	subscriptionout "github.com/AppeiYA/subora-backend/internal/subscription/ports/out"
)

type MockSubscriptionRepository struct {
	SaveFunc         func(ctx context.Context, subscription *domain.Subscription) error
	GetByIDFunc      func(ctx context.Context, userID, id string) (*domain.Subscription, error)
	ListByUserIDFunc func(ctx context.Context, userID string) ([]*domain.Subscription, error)
	UpdateCardIDFunc func(ctx context.Context, subscription *domain.Subscription) error
}

func NewMockSubscriptionRepository() *MockSubscriptionRepository {
	return &MockSubscriptionRepository{
		SaveFunc: func(ctx context.Context, subscription *domain.Subscription) error {
			return nil
		},
		GetByIDFunc: func(ctx context.Context, userID, id string) (*domain.Subscription, error) {
			return ValidSubscription(), nil
		},
		ListByUserIDFunc: func(ctx context.Context, userID string) ([]*domain.Subscription, error) {
			return []*domain.Subscription{}, nil
		},
		UpdateCardIDFunc: func(ctx context.Context, subscription *domain.Subscription) error {
			return nil
		},
	}
}

func (m *MockSubscriptionRepository) Save(ctx context.Context, subscription *domain.Subscription) error {
	return m.SaveFunc(ctx, subscription)
}

func (m *MockSubscriptionRepository) GetByID(ctx context.Context, userID, id string) (*domain.Subscription, error) {
	return m.GetByIDFunc(ctx, userID, id)
}

func (m *MockSubscriptionRepository) ListByUserID(ctx context.Context, userID string) ([]*domain.Subscription, error) {
	return m.ListByUserIDFunc(ctx, userID)
}

func (m *MockSubscriptionRepository) UpdateCardID(ctx context.Context, subscription *domain.Subscription) error {
	return m.UpdateCardIDFunc(ctx, subscription)
}

var _ subscriptionout.SubscriptionRepository = (*MockSubscriptionRepository)(nil)
