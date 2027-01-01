package usecase

import (
	"context"
	"errors"

	"github.com/AppeiYA/subora-backend/internal/card/domain"
	cardin "github.com/AppeiYA/subora-backend/internal/card/ports/in"
	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

var ErrCardNotReadyForTopup = customerrors.NewConflictError("card is not ready for top-ups")

type CreateOrderUsecase struct {
	provider cardout.CardProvider
	cards    cardout.CardRepository
	orders   cardout.CardOrderRepository
	idGen    cardout.IDGenerator
	tx       cardout.TransactionManager
}

func NewCreateOrderUsecase(
	provider cardout.CardProvider,
	cards cardout.CardRepository,
	orders cardout.CardOrderRepository,
	idGen cardout.IDGenerator,
	tx cardout.TransactionManager,
) *CreateOrderUsecase {
	return &CreateOrderUsecase{
		provider: provider,
		cards:    cards,
		orders:   orders,
		idGen:    idGen,
		tx:       tx,
	}
}

func (u *CreateOrderUsecase) Execute(ctx context.Context, req cardin.CreateOrderRequest) (*cardin.OrderResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.UserID == "" {
		return nil, customerrors.NewUnauthorizedError("authenticated user is required")
	}
	if req.AmountMinor <= 0 {
		return nil, shareddomain.ErrInvalidAmount
	}

	purpose := domain.PurposeCard
	var card *domain.VirtualCard
	if req.CardID != "" {
		var err error
		card, err = getOwnedCard(ctx, u.cards, req.UserID, req.CardID)
		if err != nil {
			return nil, err
		}
		if card.Status() != domain.StatusActive && card.Status() != domain.StatusFrozen {
			return nil, ErrCardNotReadyForTopup
		}
		purpose = domain.PurposeTopup
	}

	orderID, err := u.idGen.GenerateID(domain.CardOrderIDPrefix)
	if err != nil {
		return nil, err
	}
	idempotencyKey, err := u.idGen.GenerateID("idem")
	if err != nil {
		return nil, err
	}

	order, err := domain.NewCardOrder(orderID, req.UserID, purpose, req.AmountMinor, idempotencyKey)
	if err != nil {
		return nil, err
	}
	if card != nil {
		if err := order.SetCardID(card.ID()); err != nil {
			return nil, err
		}
	}

	// Save the order and its idempotency key before calling the provider.
	if err := u.tx.WithinTransaction(ctx, func(txCtx context.Context) error {
		return u.orders.Save(txCtx, order)
	}); err != nil {
		if errors.Is(err, domain.ErrOrderInvalidStatus) {
			return nil, domain.ErrOrderInvalidStatus
		}
		return nil, err
	}

	payment, err := ensureProviderPayment(ctx, u.provider, u.orders, u.cards, order)
	if err != nil {
		return nil, err
	}
	return toOrderResponse(order, payment), nil
}
