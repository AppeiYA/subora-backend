package cardout

import (
	"context"

	"github.com/AppeiYA/subora-backend/internal/card/domain"
)

// CardOrderRepository persists card orders. User-facing reads are scoped by
// user ID; provider callbacks look orders up by provider payment ID.
type CardOrderRepository interface {
	Save(ctx context.Context, order *domain.CardOrder) error
	Update(ctx context.Context, order *domain.CardOrder) error
	GetByID(ctx context.Context, userID, id string) (*domain.CardOrder, error)
	GetByProviderPaymentID(ctx context.Context, providerPaymentID string) (*domain.CardOrder, error)
}
