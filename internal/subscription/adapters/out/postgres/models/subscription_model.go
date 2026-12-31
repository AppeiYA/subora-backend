package models

import (
	"time"

	"github.com/AppeiYA/subora-backend/internal/subscription/domain"
)

type SubscriptionModel struct {
	ID              string     `db:"id"`
	UserID          string     `db:"user_id"`
	Name            string     `db:"name"`
	AmountMinor     int64      `db:"amount_minor"`
	Currency        string     `db:"currency"`
	BillingCycle    string     `db:"billing_cycle"`
	NextBillingDate time.Time  `db:"next_billing_date"`
	IsTrial         bool       `db:"is_trial"`
	Status          string     `db:"status"`
	CardID          *string    `db:"card_id"`
	CreatedAt       time.Time  `db:"created_at"`
	UpdatedAt       *time.Time `db:"updated_at"`
}

func (m SubscriptionModel) ToDomain() (*domain.Subscription, error) {
	return domain.ReconstituteSubscription(
		m.ID,
		m.UserID,
		m.Name,
		m.AmountMinor,
		m.Currency,
		m.BillingCycle,
		m.NextBillingDate,
		m.IsTrial,
		m.Status,
		m.CreatedAt,
		m.UpdatedAt,
		m.CardID,
	)
}

func FromDomain(subscription *domain.Subscription) *SubscriptionModel {
	updatedAt := subscription.UpdatedAt()
	if updatedAt == nil {
		createdAt := subscription.CreatedAt()
		updatedAt = &createdAt
	}

	return &SubscriptionModel{
		ID:              subscription.ID(),
		UserID:          subscription.UserID(),
		Name:            subscription.Name(),
		AmountMinor:     subscription.Amount().AmountMinor(),
		Currency:        subscription.Amount().Currency(),
		BillingCycle:    subscription.BillingCycle().Value(),
		NextBillingDate: subscription.NextBillingDate(),
		IsTrial:         subscription.IsTrial(),
		Status:          subscription.Status().Value(),
		CardID:          subscription.CardID(),
		CreatedAt:       subscription.CreatedAt(),
		UpdatedAt:       updatedAt,
	}
}
