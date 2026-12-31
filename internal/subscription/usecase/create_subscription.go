package usecase

import (
	"context"
	"time"

	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
	"github.com/AppeiYA/subora-backend/internal/subscription/domain"
	subscriptionin "github.com/AppeiYA/subora-backend/internal/subscription/ports/in"
	subscriptionout "github.com/AppeiYA/subora-backend/internal/subscription/ports/out"
)

const dateLayout = "2006-01-02"

type CreateSubscriptionUsecase struct {
	repository  subscriptionout.SubscriptionRepository
	idGenerator subscriptionout.IDGenerator
	txManager   subscriptionout.TransactionManager
}

func NewCreateSubscriptionUsecase(
	repository subscriptionout.SubscriptionRepository,
	idGenerator subscriptionout.IDGenerator,
	txManager subscriptionout.TransactionManager,
) *CreateSubscriptionUsecase {
	return &CreateSubscriptionUsecase{
		repository:  repository,
		idGenerator: idGenerator,
		txManager:   txManager,
	}
}

func (u *CreateSubscriptionUsecase) Execute(ctx context.Context, req subscriptionin.CreateSubscriptionRequest) (*subscriptionin.SubscriptionResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.UserID == "" {
		return nil, customerrors.NewUnauthorizedError("authenticated user is required")
	}

	amount, err := shareddomain.NewMoney(req.AmountMinor, req.Currency)
	if err != nil {
		return nil, err
	}

	cycle, err := domain.ParseBillingCycle(req.BillingCycle)
	if err != nil {
		return nil, err
	}

	nextBillingDate, err := time.Parse(dateLayout, req.NextBillingDate)
	if err != nil {
		return nil, domain.ErrInvalidBillingDate
	}

	id, err := u.idGenerator.GenerateID(domain.SubscriptionIDPrefix)
	if err != nil {
		return nil, err
	}

	subscription, err := domain.NewSubscription(
		id,
		req.UserID,
		req.Name,
		amount,
		cycle,
		nextBillingDate,
		req.IsTrial,
	)
	if err != nil {
		return nil, err
	}

	// The write runs in a transaction so related records (for example a
	// virtual card) can be added to the same unit of work later. Nothing
	// external is called inside this block.
	if err := u.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		return u.repository.Save(txCtx, subscription)
	}); err != nil {
		return nil, err
	}

	response := toResponse(subscription)
	return &response, nil
}
