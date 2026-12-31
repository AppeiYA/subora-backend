package cardin

import "context"

type CardResponse struct {
	ID           string `json:"id"`
	Status       string `json:"status"`
	Last4        string `json:"last4"`
	BalanceMinor int64  `json:"balance_minor"`
}

type ListCardsRequest struct {
	UserID string
}

type ListCardsUsecaseInt interface {
	Execute(ctx context.Context, req ListCardsRequest) ([]CardResponse, error)
}

type GetCardRequest struct {
	UserID string
	CardID string
}

type GetCardUsecaseInt interface {
	Execute(ctx context.Context, req GetCardRequest) (*CardResponse, error)
}

type FreezeCardUsecaseInt interface {
	Execute(ctx context.Context, req GetCardRequest) (*CardResponse, error)
}

type UnfreezeCardUsecaseInt interface {
	Execute(ctx context.Context, req GetCardRequest) (*CardResponse, error)
}
