package subscriptionin

import (
	"context"
	"time"
)

type CreateSubscriptionRequest struct {
	UserID          string
	Name            string
	AmountMinor     int64
	Currency        string
	BillingCycle    string
	NextBillingDate string
	IsTrial         bool
}

// SubscriptionResponse is the API read model of a subscription. Dates are
// YYYY-MM-DD and CreatedAt is a timestamp (serialized as RFC 3339).
type SubscriptionResponse struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	AmountMinor     int64     `json:"amount_minor"`
	Currency        string    `json:"currency"`
	BillingCycle    string    `json:"billing_cycle"`
	NextBillingDate string    `json:"next_billing_date"`
	IsTrial         bool      `json:"is_trial"`
	Status          string    `json:"status"`
	CardID          *string   `json:"card_id,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}

type CreateSubscriptionUsecaseInt interface {
	Execute(ctx context.Context, req CreateSubscriptionRequest) (*SubscriptionResponse, error)
}
