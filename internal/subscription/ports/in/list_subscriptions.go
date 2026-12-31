package subscriptionin

import "context"

type ListSubscriptionsRequest struct {
	UserID string
}

type ListSubscriptionsUsecaseInt interface {
	Execute(ctx context.Context, req ListSubscriptionsRequest) ([]SubscriptionResponse, error)
}
