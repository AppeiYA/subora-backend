package cardin

import "context"

type ProcessWebhookRequest struct {
	RawBody   []byte
	Signature string
}

type ProcessWebhookUsecaseInt interface {
	Execute(ctx context.Context, req ProcessWebhookRequest) error
}
