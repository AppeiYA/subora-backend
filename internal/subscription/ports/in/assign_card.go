package subscriptionin

import "context"

type AssignCardRequest struct {
	UserID         string
	SubscriptionID string
	CardID         string
}

type AssignCardUsecaseInt interface {
	Execute(ctx context.Context, req AssignCardRequest) (*SubscriptionResponse, error)
}
