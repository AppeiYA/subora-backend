package usecase

import (
	"context"
	"strings"

	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
	"github.com/AppeiYA/subora-backend/internal/subscription/domain"
	subscriptionin "github.com/AppeiYA/subora-backend/internal/subscription/ports/in"
	subscriptionout "github.com/AppeiYA/subora-backend/internal/subscription/ports/out"
)

type AssignCardUsecase struct {
	repository  subscriptionout.SubscriptionRepository
	cardChecker subscriptionout.CardChecker
	txManager   subscriptionout.TransactionManager
}

func NewAssignCardUsecase(
	repository subscriptionout.SubscriptionRepository,
	cardChecker subscriptionout.CardChecker,
	txManager subscriptionout.TransactionManager,
) *AssignCardUsecase {
	return &AssignCardUsecase{
		repository:  repository,
		cardChecker: cardChecker,
		txManager:   txManager,
	}
}

func (u *AssignCardUsecase) Execute(ctx context.Context, req subscriptionin.AssignCardRequest) (*subscriptionin.SubscriptionResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.UserID == "" {
		return nil, customerrors.NewUnauthorizedError("authenticated user is required")
	}
	cardID := strings.TrimSpace(req.CardID)
	if cardID == "" {
		return nil, domain.ErrCardIDRequired
	}

	subscription, err := u.repository.GetByID(ctx, req.UserID, req.SubscriptionID)
	if err != nil {
		return nil, err
	}
	if err := u.cardChecker.EnsureOwned(ctx, req.UserID, cardID); err != nil {
		return nil, err
	}
	if err := subscription.AssignCard(cardID); err != nil {
		return nil, err
	}

	if err := u.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		return u.repository.UpdateCardID(txCtx, subscription)
	}); err != nil {
		return nil, err
	}

	response := toResponse(subscription)
	return &response, nil
}
