package subscriptionhttp

import (
	"time"

	subscriptionin "github.com/AppeiYA/subora-backend/internal/subscription/ports/in"
)

type createSubscriptionRequest struct {
	Name            string `json:"name" binding:"required"`
	AmountMinor     int64  `json:"amount_minor" binding:"required,gt=0"`
	Currency        string `json:"currency" binding:"required"`
	BillingCycle    string `json:"billing_cycle" binding:"required"`
	NextBillingDate string `json:"next_billing_date" binding:"required"`
	IsTrial         bool   `json:"is_trial"`
}

type assignCardRequest struct {
	CardID string `json:"card_id" binding:"required"`
}

type Subscription struct {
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

func toJSON(sub subscriptionin.SubscriptionResponse) Subscription {
	return Subscription{
		ID:              sub.ID,
		Name:            sub.Name,
		AmountMinor:     sub.AmountMinor,
		Currency:        sub.Currency,
		BillingCycle:    sub.BillingCycle,
		NextBillingDate: sub.NextBillingDate,
		IsTrial:         sub.IsTrial,
		Status:          sub.Status,
		CardID:          sub.CardID,
		CreatedAt:       sub.CreatedAt,
	}
}
