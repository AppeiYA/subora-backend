package fake

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
)

// CardProvider is an in-memory fake of the card provider for unit tests and
// local work. It keeps no real card numbers, CVVs or one-time codes.
type CardProvider struct {
	mu           sync.Mutex
	nextCardID   int
	nextPayID    int
	nextTxID     int
	cards        map[string]*fakeCard
	payments     map[string]*fakePayment
	transactions map[string][]cardout.Transaction
}

type fakeCard struct {
	card              cardout.ProviderCard
	activationPending bool
}

type fakePayment struct {
	payment     cardout.ProviderPayment
	amountMinor int64
	paid        bool
}

func NewCardProvider() *CardProvider {
	return &CardProvider{
		cards:        make(map[string]*fakeCard),
		payments:     make(map[string]*fakePayment),
		transactions: make(map[string][]cardout.Transaction),
	}
}

var _ cardout.CardProvider = (*CardProvider)(nil)
var _ cardout.SandboxSimulator = (*CardProvider)(nil)

func (p *CardProvider) Pricing(ctx context.Context) (*cardout.Pricing, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &cardout.Pricing{
		OnlineCard: cardout.OnlinePricing{
			CardIssueMinor:     1005,
			TopupFeePercent:    "3.8",
			TopupFixedFeeMinor: 10,
			TopupMinMinor:      500,
		},
	}, nil
}

func (p *CardProvider) CreatePayment(ctx context.Context, req cardout.CreatePaymentRequest) (*cardout.ProviderPayment, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.AmountMinor <= 0 {
		return nil, cardout.ErrProviderConflict
	}
	if req.IdempotencyKey == "" {
		return nil, cardout.ErrProviderConflict
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if req.Type == "topup" {
		card, ok := p.cards[req.ProviderCardID]
		if !ok {
			return nil, cardout.ErrProviderCardNotFound
		}
		if card.card.Status == "failed" || card.card.Status == "closed" {
			return nil, cardout.ErrProviderCardNotReady
		}
	}

	p.nextPayID++
	id := fmt.Sprintf("fake_pay_%d", p.nextPayID)
	payAmount := req.AmountMinor + topupFee(req.AmountMinor)
	if req.Type == "card" {
		payAmount += 1005
	}
	payment := cardout.ProviderPayment{
		ProviderPaymentID: id,
		Status:            "waiting",
		Purpose:           req.Type,
		ProviderCardID:    req.ProviderCardID,
		ClientRef:         req.ClientRef,
		AmountMinor:       req.AmountMinor,
		PriceMinor:        payAmount,
		PayAmountMinor:    payAmount,
		PayCurrency:       "USDC",
		PayNetwork:        "solana",
		PayAddress:        "fake_address_" + id,
		CheckoutURL:       "https://sandbox.vibed.test/pay/" + id,
		ExpiresAt:         time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339),
	}
	p.payments[id] = &fakePayment{payment: payment, amountMinor: req.AmountMinor}
	copy := payment
	return &copy, nil
}

func topupFee(amountMinor int64) int64 {
	// 3.8% rounded down to the cent, plus the 0.10 USD fixed fee.
	return (amountMinor*38)/1000 + 10
}

func (p *CardProvider) GetPayment(ctx context.Context, providerPaymentID string) (*cardout.ProviderPayment, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	payment, ok := p.payments[providerPaymentID]
	if !ok {
		return nil, cardout.ErrProviderCardNotFound
	}
	copy := payment.payment
	return &copy, nil
}

func (p *CardProvider) PayPayment(ctx context.Context, providerPaymentID, idempotencyKey string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(idempotencyKey) == "" {
		return cardout.ErrProviderConflict
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	payment, ok := p.payments[providerPaymentID]
	if !ok {
		return cardout.ErrProviderCardNotFound
	}
	if payment.paid {
		return nil
	}
	payment.paid = true
	payment.payment.Status = "completed"

	if payment.payment.Purpose == "card" {
		p.nextCardID++
		cardID := fmt.Sprintf("fake_card_%d", p.nextCardID)
		card := &fakeCard{
			card: cardout.ProviderCard{
				ProviderCardID: cardID,
				Status:         "active",
				Frozen:         false,
				Last4:          "4242",
				BalanceMinor:   payment.amountMinor,
				Currency:       shareddomain.CurrencyUSD,
			},
		}
		p.cards[cardID] = card
		payment.payment.ProviderCardID = cardID
	} else {
		card, ok := p.cards[payment.payment.ProviderCardID]
		if !ok {
			payment.payment.Status = "failed"
			return nil
		}
		card.card.BalanceMinor += payment.amountMinor
	}
	return nil
}

func (p *CardProvider) CreateTransaction(ctx context.Context, req cardout.SandboxTransactionRequest) (*cardout.SandboxTransactionResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.Outcome != "approved" && req.Outcome != "declined" {
		return nil, cardout.ErrProviderConflict
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	card, ok := p.cards[req.ProviderCardID]
	if !ok {
		return nil, cardout.ErrProviderCardNotFound
	}
	p.nextTxID++
	txID := fmt.Sprintf("fake_tx_%d", p.nextTxID)
	description := req.Merchant
	if description == "" {
		description = "SANDBOX"
	}

	status := "success"
	var declineReason *string
	if card.card.Frozen {
		status = "declined"
		reason := "card_frozen"
		declineReason = &reason
	} else if req.Outcome == "declined" {
		status = "declined"
		reason := "sandbox_declined"
		declineReason = &reason
	} else if card.card.BalanceMinor < req.AmountMinor {
		status = "declined"
		reason := "insufficient_funds"
		declineReason = &reason
	} else {
		card.card.BalanceMinor -= req.AmountMinor
	}

	amount := -req.AmountMinor
	if status == "declined" {
		amount = -req.AmountMinor
	}
	p.transactions[req.ProviderCardID] = append(p.transactions[req.ProviderCardID], cardout.Transaction{
		ID:            txID,
		Description:   description,
		AmountMinor:   amount,
		Status:        status,
		DeclineReason: declineReason,
		Date:          time.Now().UTC().Format(time.RFC3339),
	})
	return &cardout.SandboxTransactionResult{
		ID:            txID,
		Status:        status,
		DeclineReason: declineReason,
	}, nil
}

func (p *CardProvider) ActivateCard(ctx context.Context, providerCardID, idempotencyKey string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	card, ok := p.cards[providerCardID]
	if !ok {
		return cardout.ErrProviderCardNotFound
	}
	card.activationPending = false
	if card.card.Status == "pending" {
		card.card.Status = "active"
	}
	return nil
}

func (p *CardProvider) GetCard(ctx context.Context, providerCardID string) (*cardout.ProviderCard, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	card, ok := p.cards[providerCardID]
	if !ok {
		return nil, cardout.ErrProviderCardNotFound
	}
	copy := card.card
	return &copy, nil
}

func (p *CardProvider) Reveal(ctx context.Context, providerCardID string) (*cardout.RevealedCard, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	card, ok := p.cards[providerCardID]
	if !ok {
		return nil, cardout.ErrProviderCardNotFound
	}
	if card.card.Status == "pending" || card.activationPending {
		return nil, cardout.ErrProviderCardNotActive
	}
	return &cardout.RevealedCard{
		Number:         "4242424242424242",
		CVV:            "123",
		Expiry:         "12/29",
		BillingAddress: "123 Sandbox Street, Test City",
	}, nil
}

func (p *CardProvider) Freeze(ctx context.Context, providerCardID, idempotencyKey string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(idempotencyKey) == "" {
		return cardout.ErrProviderConflict
	}
	return p.setStatus(providerCardID, "frozen", true)
}

func (p *CardProvider) Unfreeze(ctx context.Context, providerCardID, idempotencyKey string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(idempotencyKey) == "" {
		return cardout.ErrProviderConflict
	}
	return p.setStatus(providerCardID, "active", false)
}

func (p *CardProvider) ListTransactions(ctx context.Context, providerCardID string) ([]cardout.Transaction, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	if _, ok := p.cards[providerCardID]; !ok {
		return nil, cardout.ErrProviderCardNotFound
	}
	items := p.transactions[providerCardID]
	out := make([]cardout.Transaction, len(items))
	copy(out, items)
	return out, nil
}

func (p *CardProvider) ListCodes(ctx context.Context, providerCardID string) (*cardout.CodesResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	if _, ok := p.cards[providerCardID]; !ok {
		return nil, cardout.ErrProviderCardNotFound
	}
	return &cardout.CodesResult{
		Codes:            []cardout.VerificationCode{},
		WalletCodeStatus: "none",
	}, nil
}

func (p *CardProvider) setStatus(providerCardID, status string, frozen bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	card, ok := p.cards[providerCardID]
	if !ok {
		return cardout.ErrProviderCardNotFound
	}
	if card.card.Status == "failed" || card.card.Status == "closed" {
		return cardout.ErrProviderCardNotReady
	}
	card.card.Status = status
	card.card.Frozen = frozen
	return nil
}
