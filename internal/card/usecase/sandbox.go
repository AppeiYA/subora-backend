package usecase

import (
	"context"
	"strings"

	"github.com/AppeiYA/subora-backend/internal/card/domain"
	cardin "github.com/AppeiYA/subora-backend/internal/card/ports/in"
	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

type PayOrderUsecase struct {
	provider  cardout.CardProvider
	orders    cardout.CardOrderRepository
	simulator cardout.SandboxSimulator
	payments  *PaymentService
}

func NewPayOrderUsecase(
	provider cardout.CardProvider,
	orders cardout.CardOrderRepository,
	simulator cardout.SandboxSimulator,
	payments *PaymentService,
) *PayOrderUsecase {
	return &PayOrderUsecase{
		provider:  provider,
		orders:    orders,
		simulator: simulator,
		payments:  payments,
	}
}

func (u *PayOrderUsecase) Execute(ctx context.Context, req cardin.PayOrderRequest) (*cardin.OrderStatusResponse, error) {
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
		return nil, customerrors.NewConflictError("order has no payment yet")
	}

	key := "sandbox-pay-" + order.ID()
	if err := u.simulator.PayPayment(ctx, order.ProviderPaymentID(), key); err != nil {
		return nil, err
	}
	payment, err := u.provider.GetPayment(ctx, order.ProviderPaymentID())
	if err != nil {
		return nil, err
	}
	if err := u.payments.ApplyPayment(ctx, order, payment); err != nil {
		return nil, err
	}
	return toOrderStatusResponse(order, nil), nil
}

type SandboxTransactionUsecase struct {
	simulator cardout.SandboxSimulator
	cards     cardout.CardRepository
	idGen     cardout.IDGenerator
}

func NewSandboxTransactionUsecase(
	simulator cardout.SandboxSimulator,
	cards cardout.CardRepository,
	idGen cardout.IDGenerator,
) *SandboxTransactionUsecase {
	return &SandboxTransactionUsecase{
		simulator: simulator,
		cards:     cards,
		idGen:     idGen,
	}
}

func (u *SandboxTransactionUsecase) Execute(ctx context.Context, req cardin.SandboxTransactionInput) (*cardin.SandboxTransactionResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.UserID == "" {
		return nil, customerrors.NewUnauthorizedError("authenticated user is required")
	}
	if req.AmountMinor <= 0 {
		return nil, shareddomain.ErrInvalidAmount
	}
	merchant := strings.TrimSpace(req.Merchant)
	if merchant == "" {
		merchant = "SANDBOX"
	}
	outcome := strings.ToLower(strings.TrimSpace(req.Outcome))
	if outcome == "" {
		outcome = "approved"
	}
	if outcome != "approved" && outcome != "declined" {
		return nil, customerrors.NewBadRequestError("outcome must be approved or declined")
	}

	card, err := u.cards.GetByID(ctx, req.UserID, req.CardID)
	if err != nil {
		return nil, err
	}
	if card.Status() == domain.StatusFailed || card.Status() == domain.StatusClosed {
		return nil, customerrors.NewConflictError("card is not ready")
	}

	key, err := u.idGen.GenerateID("sandboxtx")
	if err != nil {
		return nil, err
	}
	result, err := u.simulator.CreateTransaction(ctx, cardout.SandboxTransactionRequest{
		IdempotencyKey: key,
		ProviderCardID: card.ProviderCardID(),
		AmountMinor:    req.AmountMinor,
		Merchant:       merchant,
		Outcome:        outcome,
	})
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, cardout.ErrProviderUnavailable
	}
	return &cardin.SandboxTransactionResponse{
		ID:            result.ID,
		Status:        result.Status,
		DeclineReason: result.DeclineReason,
	}, nil
}

type ActivateCardUsecase struct {
	provider  cardout.CardProvider
	simulator cardout.SandboxSimulator
	cards     cardout.CardRepository
}

func NewActivateCardUsecase(
	provider cardout.CardProvider,
	simulator cardout.SandboxSimulator,
	cards cardout.CardRepository,
) *ActivateCardUsecase {
	return &ActivateCardUsecase{
		provider:  provider,
		simulator: simulator,
		cards:     cards,
	}
}

func (u *ActivateCardUsecase) Execute(ctx context.Context, req cardin.ActivateCardRequest) (*cardin.CardResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.UserID == "" {
		return nil, customerrors.NewUnauthorizedError("authenticated user is required")
	}
	card, err := u.cards.GetByID(ctx, req.UserID, req.CardID)
	if err != nil {
		return nil, err
	}
	if card.Status() == domain.StatusFailed || card.Status() == domain.StatusClosed {
		return nil, customerrors.NewConflictError("card is not ready")
	}

	key := "sandbox-activate-" + card.ID() + "-" + cardStateKey(card)
	if err := u.simulator.ActivateCard(ctx, card.ProviderCardID(), key); err != nil {
		return nil, err
	}
	providerCard, err := refreshCard(ctx, u.provider, u.cards, card)
	if err != nil {
		return nil, err
	}
	resp := toCardResponse(card, providerCard.BalanceMinor)
	return &resp, nil
}
