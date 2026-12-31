package subscription

import (
	subscriptionhttp "github.com/AppeiYA/subora-backend/internal/subscription/adapters/in/http"
	subscriptionin "github.com/AppeiYA/subora-backend/internal/subscription/ports/in"
)

type SubscriptionModule struct {
	portIn  *subscriptionin.PortIn
	handler *subscriptionhttp.Handler
}

func NewSubscriptionModule(
	portIn *subscriptionin.PortIn,
	handler *subscriptionhttp.Handler,
) *SubscriptionModule {
	return &SubscriptionModule{
		portIn:  portIn,
		handler: handler,
	}
}

func (m *SubscriptionModule) PortIn() *subscriptionin.PortIn {
	return m.portIn
}

func (m *SubscriptionModule) Handler() *subscriptionhttp.Handler {
	return m.handler
}
