package usecase

import (
	"github.com/AppeiYA/subora-backend/internal/card/domain"
	cardin "github.com/AppeiYA/subora-backend/internal/card/ports/in"
	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
)

func toCardResponse(card *domain.VirtualCard, balanceMinor int64) cardin.CardResponse {
	return cardin.CardResponse{
		ID:           card.ID(),
		Status:       card.Status().Value(),
		Last4:        card.Last4(),
		BalanceMinor: balanceMinor,
	}
}

func toOrderResponse(order *domain.CardOrder, payment *cardout.ProviderPayment) *cardin.OrderResponse {
	resp := &cardin.OrderResponse{
		ID:     order.ID(),
		Status: order.Status().Value(),
		CardID: order.CardID(),
	}
	if payment != nil {
		resp.CheckoutURL = payment.CheckoutURL
		resp.PayAddress = payment.PayAddress
		resp.PayAmountMinor = payment.PayAmountMinor
		resp.PayAmount = shareddomain.FormatDecimalUSD(payment.PayAmountMinor)
		resp.PayCurrency = payment.PayCurrency
		resp.PayNetwork = payment.PayNetwork
		resp.ExpiresAt = payment.ExpiresAt
	}
	return resp
}

func toOrderStatusResponse(order *domain.CardOrder, payment *cardout.ProviderPayment) *cardin.OrderStatusResponse {
	resp := &cardin.OrderStatusResponse{
		ID:     order.ID(),
		Status: order.Status().Value(),
		CardID: order.CardID(),
	}
	if payment != nil && !order.Status().IsFinal() {
		resp.CheckoutURL = payment.CheckoutURL
		resp.PayAddress = payment.PayAddress
		resp.PayAmountMinor = payment.PayAmountMinor
		resp.PayAmount = shareddomain.FormatDecimalUSD(payment.PayAmountMinor)
		resp.PayCurrency = payment.PayCurrency
		resp.PayNetwork = payment.PayNetwork
		resp.ExpiresAt = payment.ExpiresAt
	}
	return resp
}
