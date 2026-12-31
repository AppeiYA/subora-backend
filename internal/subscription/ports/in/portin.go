package subscriptionin

type PortIn struct {
	CreateSubscription CreateSubscriptionUsecaseInt
	ListSubscriptions  ListSubscriptionsUsecaseInt
	AssignCard         AssignCardUsecaseInt
}

func NewPortIn(
	createSubscription CreateSubscriptionUsecaseInt,
	listSubscriptions ListSubscriptionsUsecaseInt,
	assignCard AssignCardUsecaseInt,
) *PortIn {
	return &PortIn{
		CreateSubscription: createSubscription,
		ListSubscriptions:  listSubscriptions,
		AssignCard:         assignCard,
	}
}
