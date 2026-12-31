package subscriptionmocks

import (
	"time"

	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
	"github.com/AppeiYA/subora-backend/internal/subscription/domain"
)

var (
	DefaultUserID = "usr-1234"
	DefaultSubID  = "sub-1234"
	DefaultName   = "Streaming Plan"
)

func ValidSubscription() *domain.Subscription {
	amount, _ := shareddomain.NewMoney(1999, "USD")
	nextBillingDate, _ := time.Parse("2006-01-02", "2027-01-15")

	subscription, _ := domain.NewSubscription(
		DefaultSubID,
		DefaultUserID,
		DefaultName,
		amount,
		domain.Monthly,
		nextBillingDate,
		false,
	)

	return subscription
}
