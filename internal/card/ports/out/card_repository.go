package cardout

import (
	"context"

	"github.com/AppeiYA/subora-backend/internal/card/domain"
)

// CardRepository persists virtual card records. Every read and write is
// scoped by user ID where the operation belongs to a user.
type CardRepository interface {
	Save(ctx context.Context, card *domain.VirtualCard) error
	GetByID(ctx context.Context, userID, id string) (*domain.VirtualCard, error)
	GetBySubscriptionID(ctx context.Context, userID, subscriptionID string) (*domain.VirtualCard, error)
	ListByUserID(ctx context.Context, userID string) ([]*domain.VirtualCard, error)
	UpdateStatus(ctx context.Context, card *domain.VirtualCard) error
}
