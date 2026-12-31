package usecase

import (
	"context"

	"github.com/AppeiYA/subora-backend/internal/card/domain"
	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
)

// refreshCard reads the live card from the provider and stores status and
// last4 changes locally. It returns the provider view, including live balance.
func refreshCard(
	ctx context.Context,
	provider cardout.CardProvider,
	cards cardout.CardRepository,
	card *domain.VirtualCard,
) (*cardout.ProviderCard, error) {
	providerCard, err := provider.GetCard(ctx, card.ProviderCardID())
	if err != nil {
		return nil, err
	}
	status, err := domain.ParseStatus(providerCard.Status)
	if err != nil {
		return nil, cardout.ErrProviderUnavailable
	}

	changed := status != card.Status()
	if status != card.Status() {
		if err := card.SyncStatus(status); err != nil {
			return nil, err
		}
	}
	if providerCard.Last4 != "" && providerCard.Last4 != card.Last4() {
		if err := card.SetLast4(providerCard.Last4); err != nil {
			return nil, cardout.ErrProviderUnavailable
		}
		changed = true
	}
	if changed {
		if err := cards.Update(ctx, card); err != nil {
			return nil, err
		}
	}
	return providerCard, nil
}

func cardStateKey(card *domain.VirtualCard) string {
	if card.UpdatedAt() != nil {
		return card.UpdatedAt().UTC().Format("20060102150405.000000000")
	}
	return card.CreatedAt().UTC().Format("20060102150405.000000000")
}
