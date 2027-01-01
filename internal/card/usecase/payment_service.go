package usecase

import (
	"context"
	"errors"

	"github.com/AppeiYA/subora-backend/internal/card/domain"
	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

// PaymentService applies normalized provider payment states to our card
// orders. It never holds a database transaction open during a provider call.
type PaymentService struct {
	provider cardout.CardProvider
	cards    cardout.CardRepository
	orders   cardout.CardOrderRepository
	idGen    cardout.IDGenerator
	tx       cardout.TransactionManager
}

func NewPaymentService(
	provider cardout.CardProvider,
	cards cardout.CardRepository,
	orders cardout.CardOrderRepository,
	idGen cardout.IDGenerator,
	tx cardout.TransactionManager,
) *PaymentService {
	return &PaymentService{
		provider: provider,
		cards:    cards,
		orders:   orders,
		idGen:    idGen,
		tx:       tx,
	}
}

// ApplyPayment updates an order from a provider payment. A completed card
// payment creates our card record first and then freezes the provider card.
func (s *PaymentService) ApplyPayment(ctx context.Context, order *domain.CardOrder, payment *cardout.ProviderPayment) error {
	if payment == nil {
		return cardout.ErrProviderUnavailable
	}
	status, err := domain.ParseOrderStatus(payment.Status)
	if err != nil {
		status = domain.OrderPending
	}

	switch status {
	case domain.OrderCompleted:
		return s.completeOrder(ctx, order, payment)
	case domain.OrderFailed, domain.OrderExpired, domain.OrderUnderpaid:
		return s.finishOrder(ctx, order, status, payment)
	default:
		return s.tx.WithinTransaction(ctx, func(txCtx context.Context) error {
			if payment.ProviderPaymentID != "" && order.ProviderPaymentID() == "" {
				_ = order.SetProviderPaymentID(payment.ProviderPaymentID)
			}
			if !order.Status().IsFinal() {
				_ = order.SetStatusForce(status)
			}
			return s.orders.Update(txCtx, order)
		})
	}
}

func (s *PaymentService) completeOrder(ctx context.Context, order *domain.CardOrder, payment *cardout.ProviderPayment) error {
	if order.Purpose() == domain.PurposeCard && payment.ProviderCardID == "" {
		return customerrors.NewCustomError("payment has no card yet", 409)
	}
	if order.Purpose() == domain.PurposeTopup && order.CardID() == nil {
		return customerrors.NewConflictError("card order has no card")
	}

	var card *domain.VirtualCard
	err := s.tx.WithinTransaction(ctx, func(txCtx context.Context) error {
		if order.Purpose() == domain.PurposeCard {
			existing, err := s.cards.GetByProviderCardID(txCtx, payment.ProviderCardID)
			if err != nil && !errors.Is(err, domain.ErrCardNotFound) {
				return err
			}
			if existing != nil {
				card = existing
			} else {
				id, err := s.idGen.GenerateID(domain.CardIDPrefix)
				if err != nil {
					return err
				}
				newCard, err := domain.NewVirtualCard(id, order.UserID(), payment.ProviderCardID)
				if err != nil {
					return err
				}
				if err := s.cards.Save(txCtx, newCard); err != nil {
					return err
				}
				card = newCard
			}
			if order.CardID() == nil || *order.CardID() != card.ID() {
				if err := order.SetCardID(card.ID()); err != nil {
					return err
				}
			}
		} else {
			var err error
			card, err = s.cards.GetByID(txCtx, order.UserID(), *order.CardID())
			if err != nil {
				return err
			}
		}

		if payment.ProviderPaymentID != "" {
			if err := order.SetProviderPaymentID(payment.ProviderPaymentID); err != nil {
				return err
			}
		}
		if err := order.SetStatusForce(domain.OrderCompleted); err != nil {
			return err
		}
		return s.orders.Update(txCtx, order)
	})
	if err != nil {
		return err
	}

	// Freeze a newly issued card after its record is safely stored. Retries
	// reuse the same idempotency key. This runs outside any transaction.
	if order.Purpose() == domain.PurposeCard && card != nil &&
		(card.Status() == domain.StatusPending || card.Status() == domain.StatusActive) {
		key := "freeze-issue-" + card.ID()
		if err := s.provider.Freeze(ctx, card.ProviderCardID(), key); err != nil {
			return err
		}
		if err := s.tx.WithinTransaction(ctx, func(txCtx context.Context) error {
			if err := card.Freeze(); err != nil {
				return err
			}
			return updateCardState(txCtx, s.cards, card)
		}); err != nil {
			return err
		}
	}

	// Fetch the issued card once from the provider to store last4 immediately
	// instead of leaving it blank until the first card retrieval. Also backfills
	// cards that were already frozen by an earlier attempt whose last4 sync did
	// not finish, and skips the provider call once last4 is known. Local status
	// stays managed by the freeze step above (provider may still report
	// activation_pending and omit last4 for a short while). GetCard is a provider
	// call, so it stays outside transactions.
	if order.Purpose() == domain.PurposeCard && card != nil && card.Last4() == "" &&
		card.Status() != domain.StatusFailed && card.Status() != domain.StatusClosed {
		if err := syncCardLast4(ctx, s.provider, s.cards, card); err != nil {
			return err
		}
	}
	return nil
}

func (s *PaymentService) finishOrder(ctx context.Context, order *domain.CardOrder, status domain.OrderStatus, payment *cardout.ProviderPayment) error {
	return s.tx.WithinTransaction(ctx, func(txCtx context.Context) error {
		if payment.ProviderPaymentID != "" && order.ProviderPaymentID() == "" {
			_ = order.SetProviderPaymentID(payment.ProviderPaymentID)
		}
		if err := order.SetStatusForce(status); err != nil {
			return err
		}
		if err := s.orders.Update(txCtx, order); err != nil {
			return err
		}
		if status == domain.OrderFailed && order.Purpose() == domain.PurposeCard && order.CardID() != nil {
			card, err := s.cards.GetByID(txCtx, order.UserID(), *order.CardID())
			if err != nil {
				if errors.Is(err, domain.ErrCardNotFound) {
					return nil
				}
				return err
			}
			if err := card.Fail(); err != nil {
				return err
			}
			return s.cards.Update(txCtx, card)
		}
		return nil
	})
}

// CancelCardByProviderID marks a card failed when the provider sends
// card.failed. An unknown provider card is ignored.
func (s *PaymentService) CancelCardByProviderID(ctx context.Context, providerCardID string) error {
	if providerCardID == "" {
		return nil
	}
	card, err := s.cards.GetByProviderCardID(ctx, providerCardID)
	if err != nil {
		if errors.Is(err, domain.ErrCardNotFound) {
			return nil
		}
		return err
	}
	return s.tx.WithinTransaction(ctx, func(txCtx context.Context) error {
		if err := card.Fail(); err != nil {
			return err
		}
		return s.cards.Update(txCtx, card)
	})
}
