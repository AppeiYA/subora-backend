package cardin

import "context"

type GetOrderRequest struct {
	UserID  string
	OrderID string
}

type OrderStatusResponse struct {
	ID     string  `json:"id"`
	Status string  `json:"status"`
	CardID *string `json:"card_id,omitempty"`
}

type GetOrderUsecaseInt interface {
	Execute(ctx context.Context, req GetOrderRequest) (*OrderStatusResponse, error)
}
