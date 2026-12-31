package subscriptionin

type PortIn struct {
	CreateSubscription CreateSubscriptionUsecaseInt
	ListSubscriptions  ListSubscriptionsUsecaseInt
}

func NewPortIn(
	createSubscription CreateSubscriptionUsecaseInt,
	listSubscriptions ListSubscriptionsUsecaseInt,
) *PortIn {
	return &PortIn{
		CreateSubscription: createSubscription,
		ListSubscriptions:  listSubscriptions,
	}
}
