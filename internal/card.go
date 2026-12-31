package app

import (
	"github.com/AppeiYA/subora-backend/internal/card"
	cardin "github.com/AppeiYA/subora-backend/internal/card/ports/in"
	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
)

// buildCard wires the card module. The scaffold has no card use cases or HTTP
// endpoints yet; the provider is injected so the real Vibed client can replace
// the fake later.
func (a *App) buildCard(provider cardout.CardProvider) *card.CardModule {
	portIn := cardin.NewPortIn()
	return card.NewCardModule(portIn, provider)
}
