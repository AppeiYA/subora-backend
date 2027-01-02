package cardin

import "context"

type GetOrderRequest struct {
	UserID  string
	OrderID string
}

type OrderStatusResponse struct {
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

type GetOrderUsecaseInt interface {
	Execute(ctx context.Context, req GetOrderRequest) (*OrderStatusResponse, error)
}
