package cardin

import "context"

type CreateOrderRequest struct {
	UserID      string
	AmountMinor int64
	CardID      string
}

// OrderResponse is the API shape of a card order. PayAmount is a decimal USD
// string (no floats) and PayAmountMinor is the same value in cents.
type OrderResponse struct {
	ID             string  `json:"id"`
	Status         string  `json:"status"`
	CardID         *string `json:"card_id,omitempty"`
	CheckoutURL    string  `json:"checkout_url,omitempty"`
	PayAddress     string  `json:"pay_address,omitempty"`
	PayAmount      string  `json:"pay_amount,omitempty"`
	PayAmountMinor int64   `json:"pay_amount_minor,omitempty"`
	PayCurrency    string  `json:"pay_currency,omitempty"`
	PayNetwork     string  `json:"pay_network,omitempty"`
	ExpiresAt      string  `json:"expires_at,omitempty"`
}

type CreateOrderUsecaseInt interface {
	Execute(ctx context.Context, req CreateOrderRequest) (*OrderResponse, error)
}
