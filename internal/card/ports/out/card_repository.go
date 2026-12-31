package cardout

import (
	"context"

	"github.com/AppeiYA/subora-backend/internal/card/domain"
)

// CardRepository persists virtual card records. Every user-facing read and
// write is scoped by user ID.
type CardRepository interface {
	Save(ctx context.Context, card *domain.VirtualCard) error
	Update(ctx context.Context, card *domain.VirtualCard) error
	GetByID(ctx context.Context, userID, id string) (*domain.VirtualCard, error)
	GetByProviderCardID(ctx context.Context, providerCardID string) (*domain.VirtualCard, error)
	ListByUserID(ctx context.Context, userID string) ([]*domain.VirtualCard, error)
}
