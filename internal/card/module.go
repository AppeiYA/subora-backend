package card

import (
	cardhttp "github.com/AppeiYA/subora-backend/internal/card/adapters/in/http"
	cardin "github.com/AppeiYA/subora-backend/internal/card/ports/in"
	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
)

type CardModule struct {
	portIn    *cardin.PortIn
	provider  cardout.CardProvider
	simulator cardout.SandboxSimulator
	handler   *cardhttp.Handler
	webhook   *cardhttp.WebhookHandler
}

func NewCardModule(
	portIn *cardin.PortIn,
	provider cardout.CardProvider,
	simulator cardout.SandboxSimulator,
	handler *cardhttp.Handler,
	webhook *cardhttp.WebhookHandler,
) *CardModule {
	return &CardModule{
		portIn:    portIn,
		provider:  provider,
		simulator: simulator,
		handler:   handler,
		webhook:   webhook,
	}
}

func (m *CardModule) PortIn() *cardin.PortIn {
	return m.portIn
}

func (m *CardModule) Provider() cardout.CardProvider {
	return m.provider
}

func (m *CardModule) Handler() *cardhttp.Handler {
	return m.handler
}

func (m *CardModule) WebhookHandler() *cardhttp.WebhookHandler {
	return m.webhook
}
