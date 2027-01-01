package usecase

import (
	"context"
	"log/slog"

	"github.com/AppeiYA/subora-backend/internal/card/domain"
	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

// ensureProviderPayment creates the provider payment for an order that has no
// provider payment ID yet. It reuses the idempotency key saved with the order,
// so a retry after a timeout never charges the customer twice.
func ensureProviderPayment(
	ctx context.Context,
	provider cardout.CardProvider,
	orders cardout.CardOrderRepository,
	cards cardout.CardRepository,
	order *domain.CardOrder,
) (*cardout.ProviderPayment, error) {
	providerCardID := ""
	if order.Purpose() == domain.PurposeTopup {
		if order.CardID() == nil {
			return nil, customerrors.NewConflictError("card order has no card")
		}
		card, err := getOwnedCard(ctx, cards, order.UserID(), *order.CardID())
		if err != nil {
			return nil, err
		}
		providerCardID = card.ProviderCardID()
	}

	payment, err := provider.CreatePayment(ctx, cardout.CreatePaymentRequest{
		IdempotencyKey: order.IdempotencyKey(),
		ClientRef:      order.UserID(),
		Type:           order.Purpose().Value(),
		AmountMinor:    order.AmountMinor(),
		ProviderCardID: providerCardID,
	})
	if err != nil {
		return nil, err
	}
	if payment == nil || payment.ProviderPaymentID == "" {
		slog.ErrorContext(ctx, "card provider returned payment without id",
			slog.String("order_id", order.ID()),
			slog.Bool("nil_payment", payment == nil),
		)
		return nil, cardout.ErrProviderUnavailable
	}
	if err := order.SetProviderPaymentID(payment.ProviderPaymentID); err != nil {
		return nil, err
	}
	status := domain.OrderWaiting
	if parsed, err := domain.ParseOrderStatus(payment.Status); err == nil {
		status = parsed
	}
	_ = order.SetStatusForce(status)
	if err := orders.Update(ctx, order); err != nil {
		return nil, err
	}
	return payment, nil
}
