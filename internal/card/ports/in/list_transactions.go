package cardin

import "context"

type ListTransactionsRequest struct {
	UserID string
	CardID string
}

type TransactionResponse struct {
	ID            string  `json:"id"`
	Description   string  `json:"description"`
	AmountMinor   int64   `json:"amount_minor"`
	Status        string  `json:"status"`
	DeclineReason *string `json:"decline_reason"`
	Date          string  `json:"date"`
}

type ListTransactionsUsecaseInt interface {
	Execute(ctx context.Context, req ListTransactionsRequest) ([]TransactionResponse, error)
}
