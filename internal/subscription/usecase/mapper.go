package usecase

import (
	"github.com/AppeiYA/subora-backend/internal/subscription/domain"
	subscriptionin "github.com/AppeiYA/subora-backend/internal/subscription/ports/in"
)

func toResponse(subscription *domain.Subscription) subscriptionin.SubscriptionResponse {
	return subscriptionin.SubscriptionResponse{
		ID:              subscription.ID(),
		Name:            subscription.Name(),
		AmountMinor:     subscription.Amount().AmountMinor(),
		Currency:        subscription.Amount().Currency(),
		BillingCycle:    subscription.BillingCycle().Value(),
		NextBillingDate: subscription.NextBillingDate().Format(dateLayout),
		IsTrial:         subscription.IsTrial(),
		Status:          subscription.Status().Value(),
		CardID:          subscription.CardID(),
		CreatedAt:       subscription.CreatedAt(),
	}
}
