package fake

import (
	"context"
	"fmt"
	"sync"

	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
)

// CardProvider is an in-memory fake of the card provider for local
// development and tests. It keeps no card numbers, CVVs or one-time codes.
type CardProvider struct {
	mu     sync.Mutex
	nextID int
	cards  map[string]*cardout.ProviderCard
}

func NewCardProvider() *CardProvider {
	return &CardProvider{
		cards: make(map[string]*cardout.ProviderCard),
	}
}

var _ cardout.CardProvider = (*CardProvider)(nil)

func (p *CardProvider) Issue(ctx context.Context, req cardout.IssueCardRequest) (*cardout.ProviderCard, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	p.nextID++
	id := fmt.Sprintf("fake_card_%d", p.nextID)
	card := &cardout.ProviderCard{
		ProviderCardID: id,
		Status:         "frozen",
		BalanceMinor:   0,
		Currency:       shareddomain.CurrencyUSD,
	}
	p.cards[id] = card

	copy := *card
	return &copy, nil
}

func (p *CardProvider) TopUp(ctx context.Context, providerCardID string, amount shareddomain.Money) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if amount.Currency() != shareddomain.CurrencyUSD {
		return shareddomain.ErrUnsupportedCurrency
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	card, ok := p.cards[providerCardID]
	if !ok {
		return cardout.ErrProviderCardNotFound
	}
	card.BalanceMinor += amount.AmountMinor()
	return nil
}

func (p *CardProvider) Freeze(ctx context.Context, providerCardID string) error {
	return p.setStatus(ctx, providerCardID, "frozen")
}

func (p *CardProvider) Unfreeze(ctx context.Context, providerCardID string) error {
	return p.setStatus(ctx, providerCardID, "active")
}

func (p *CardProvider) Get(ctx context.Context, providerCardID string) (*cardout.ProviderCard, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	card, ok := p.cards[providerCardID]
	if !ok {
		return nil, cardout.ErrProviderCardNotFound
	}
	copy := *card
	return &copy, nil
}

func (p *CardProvider) setStatus(ctx context.Context, providerCardID, status string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	card, ok := p.cards[providerCardID]
	if !ok {
		return cardout.ErrProviderCardNotFound
	}
	card.Status = status
	return nil
}
