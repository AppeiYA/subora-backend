package app

import (
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/db"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/generator"
	"github.com/AppeiYA/subora-backend/internal/subscription"
	subscriptionhttp "github.com/AppeiYA/subora-backend/internal/subscription/adapters/in/http"
	subscriptionpostgres "github.com/AppeiYA/subora-backend/internal/subscription/adapters/out/postgres"
	subscriptionin "github.com/AppeiYA/subora-backend/internal/subscription/ports/in"
	subscriptionusecase "github.com/AppeiYA/subora-backend/internal/subscription/usecase"
)

// buildSubscription wires the subscription use cases to their adapters.
func (a *App) buildSubscription(
	baseRepo db.Repository,
	idGen *generator.IDGenerator,
	txManager *db.TransactionManager,
) *subscription.SubscriptionModule {
	subscriptionRepository := subscriptionpostgres.NewSubscriptionRepository(baseRepo)

	createSubscriptionUsecase := subscriptionusecase.NewCreateSubscriptionUsecase(
		subscriptionRepository,
		idGen,
		txManager,
	)
	listSubscriptionsUsecase := subscriptionusecase.NewListSubscriptionsUsecase(subscriptionRepository)

	portIn := subscriptionin.NewPortIn(createSubscriptionUsecase, listSubscriptionsUsecase)
	handler := subscriptionhttp.NewHandler(portIn)

	return subscription.NewSubscriptionModule(portIn, handler)
}
