package card

import (
	cardin "github.com/AppeiYA/subora-backend/internal/card/ports/in"
	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
)

type CardModule struct {
	portIn   *cardin.PortIn
	provider cardout.CardProvider
}

func NewCardModule(portIn *cardin.PortIn, provider cardout.CardProvider) *CardModule {
	return &CardModule{
		portIn:   portIn,
		provider: provider,
	}
}

func (m *CardModule) PortIn() *cardin.PortIn {
	return m.portIn
}

func (m *CardModule) Provider() cardout.CardProvider {
	return m.provider
}
