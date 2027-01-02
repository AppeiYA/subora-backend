package usecase

import (
	"context"

	cardin "github.com/AppeiYA/subora-backend/internal/card/ports/in"
	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

type GetOrderUsecase struct {
	provider cardout.CardProvider
	cards    cardout.CardRepository
	orders   cardout.CardOrderRepository
	payments *PaymentService
}

func NewGetOrderUsecase(
	provider cardout.CardProvider,
	cards cardout.CardRepository,
	orders cardout.CardOrderRepository,
	payments *PaymentService,
) *GetOrderUsecase {
	return &GetOrderUsecase{
		provider: provider,
		cards:    cards,
		orders:   orders,
		payments: payments,
	}
}

// Execute returns an order after reconciling it with the provider. This lets a
// user's order finish even when a webhook was missed.
func (u *GetOrderUsecase) Execute(ctx context.Context, req cardin.GetOrderRequest) (*cardin.OrderStatusResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.UserID == "" {
		return nil, customerrors.NewUnauthorizedError("authenticated user is required")
	}

	order, err := u.orders.GetByID(ctx, req.UserID, req.OrderID)
	if err != nil {
		return nil, err
	}

	if order.ProviderPaymentID() == "" {
		if _, err := ensureProviderPayment(ctx, u.provider, u.orders, u.cards, order); err != nil {
			return nil, err
		}
	}

	payment, err := u.provider.GetPayment(ctx, order.ProviderPaymentID())
	if err != nil {
		return nil, err
	}
	if err := u.payments.ApplyPayment(ctx, order, payment); err != nil {
		return nil, err
	}
	return toOrderStatusResponse(order, payment), nil
}
