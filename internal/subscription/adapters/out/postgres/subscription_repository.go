package subscriptionpostgres

import (
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/db"
	subscriptionout "github.com/AppeiYA/subora-backend/internal/subscription/ports/out"
)

type SubscriptionRepository struct {
	repository db.Repository
}

func NewSubscriptionRepository(repository db.Repository) *SubscriptionRepository {
	return &SubscriptionRepository{
		repository: repository,
	}
}

var _ subscriptionout.SubscriptionRepository = (*SubscriptionRepository)(nil)
