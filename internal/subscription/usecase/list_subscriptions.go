package usecase

import (
	"context"

	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
	subscriptionin "github.com/AppeiYA/subora-backend/internal/subscription/ports/in"
	subscriptionout "github.com/AppeiYA/subora-backend/internal/subscription/ports/out"
)

type ListSubscriptionsUsecase struct {
	repository subscriptionout.SubscriptionRepository
}

func NewListSubscriptionsUsecase(repository subscriptionout.SubscriptionRepository) *ListSubscriptionsUsecase {
	return &ListSubscriptionsUsecase{
		repository: repository,
	}
}

func (u *ListSubscriptionsUsecase) Execute(ctx context.Context, req subscriptionin.ListSubscriptionsRequest) ([]subscriptionin.SubscriptionResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.UserID == "" {
		return nil, customerrors.NewUnauthorizedError("authenticated user is required")
	}

	subscriptions, err := u.repository.ListByUserID(ctx, req.UserID)
	if err != nil {
		return nil, err
	}

	responses := make([]subscriptionin.SubscriptionResponse, 0, len(subscriptions))
	for _, subscription := range subscriptions {
		responses = append(responses, toResponse(subscription))
	}

	return responses, nil
}
