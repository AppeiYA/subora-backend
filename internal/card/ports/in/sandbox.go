package cardin

import "context"

type PayOrderRequest struct {
	UserID  string
	OrderID string
}

type PayOrderUsecaseInt interface {
	Execute(ctx context.Context, req PayOrderRequest) (*OrderStatusResponse, error)
}

type SandboxTransactionInput struct {
	UserID      string
	CardID      string
	AmountMinor int64
	Merchant    string
	Outcome     string
}

type SandboxTransactionResponse struct {
	ID            string  `json:"id,omitempty"`
	Status        string  `json:"status"`
	DeclineReason *string `json:"decline_reason"`
}

type SandboxTransactionUsecaseInt interface {
	Execute(ctx context.Context, req SandboxTransactionInput) (*SandboxTransactionResponse, error)
}

type ActivateCardRequest struct {
	UserID string
	CardID string
}

type ActivateCardUsecaseInt interface {
	Execute(ctx context.Context, req ActivateCardRequest) (*CardResponse, error)
}
