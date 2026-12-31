package fake

import (
	"context"
	"errors"
	"testing"

	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
)

func TestCardProvider_Lifecycle(t *testing.T) {
	t.Parallel()

	provider := NewCardProvider()
	ctx := context.Background()

	pricing, err := provider.Pricing(ctx)
	if err != nil {
		t.Fatalf("Pricing: %v", err)
	}
	if pricing.OnlineCard.CardIssueMinor != 1005 {
		t.Fatalf("issue price = %d, want 1005", pricing.OnlineCard.CardIssueMinor)
	}

	payment, err := provider.CreatePayment(ctx, cardout.CreatePaymentRequest{
		IdempotencyKey: "idem-1",
		ClientRef:      "usr-1",
		Type:           "card",
		AmountMinor:    2000,
	})
	if err != nil {
		t.Fatalf("CreatePayment: %v", err)
	}
	if payment.Status != "waiting" || payment.PayAmountMinor <= 2000 {
		t.Fatalf("unexpected payment: %+v", payment)
	}

	if err := provider.PayPayment(ctx, payment.ProviderPaymentID, "sandbox-pay"); err != nil {
		t.Fatalf("PayPayment: %v", err)
	}
	paid, err := provider.GetPayment(ctx, payment.ProviderPaymentID)
	if err != nil {
		t.Fatalf("GetPayment: %v", err)
	}
	if paid.Status != "completed" || paid.ProviderCardID == "" {
		t.Fatalf("paid payment = %+v, want completed with card", paid)
	}

	card, err := provider.GetCard(ctx, paid.ProviderCardID)
	if err != nil {
		t.Fatalf("GetCard: %v", err)
	}
	if card.Status != "active" || card.Last4 != "4242" {
		t.Fatalf("unexpected card: %+v", card)
	}

	if err := provider.Freeze(ctx, paid.ProviderCardID, "freeze-1"); err != nil {
		t.Fatalf("Freeze: %v", err)
	}
	card, _ = provider.GetCard(ctx, paid.ProviderCardID)
	if card.Status != "frozen" || !card.Frozen {
		t.Fatalf("card after freeze = %+v, want frozen", card)
	}

	revealed, err := provider.Reveal(ctx, paid.ProviderCardID)
	if err != nil {
		t.Fatalf("Reveal: %v", err)
	}
	if revealed.Number == "" || revealed.CVV == "" || revealed.Expiry == "" {
		t.Fatalf("unexpected revealed card: %+v", revealed)
	}

	tx, err := provider.CreateTransaction(ctx, cardout.SandboxTransactionRequest{
		IdempotencyKey: "tx-1",
		ProviderCardID: paid.ProviderCardID,
		AmountMinor:    1250,
		Merchant:       "AMAZON",
		Outcome:        "approved",
	})
	if err != nil {
		t.Fatalf("CreateTransaction: %v", err)
	}
	if tx.Status != "declined" || tx.DeclineReason == nil {
		t.Fatalf("frozen card transaction = %+v, want declined with reason", tx)
	}
	transactions, err := provider.ListTransactions(ctx, paid.ProviderCardID)
	if err != nil {
		t.Fatalf("ListTransactions: %v", err)
	}
	if len(transactions) != 1 || transactions[0].AmountMinor != -1250 {
		t.Fatalf("transactions = %+v, want one with -1250", transactions)
	}

	if err := provider.Unfreeze(ctx, paid.ProviderCardID, "unfreeze-1"); err != nil {
		t.Fatalf("Unfreeze: %v", err)
	}
	tx, err = provider.CreateTransaction(ctx, cardout.SandboxTransactionRequest{
		IdempotencyKey: "tx-2",
		ProviderCardID: paid.ProviderCardID,
		AmountMinor:    1250,
		Merchant:       "AMAZON",
		Outcome:        "approved",
	})
	if err != nil {
		t.Fatalf("CreateTransaction approved: %v", err)
	}
	if tx.Status != "success" {
		t.Fatalf("transaction status = %q, want success", tx.Status)
	}
	codes, err := provider.ListCodes(ctx, paid.ProviderCardID)
	if err != nil {
		t.Fatalf("ListCodes: %v", err)
	}
	if len(codes.Codes) != 0 {
		t.Fatalf("codes = %+v, want empty", codes.Codes)
	}

	if _, err := provider.GetCard(ctx, "missing"); !errors.Is(err, cardout.ErrProviderCardNotFound) {
		t.Errorf("expected ErrProviderCardNotFound, got %v", err)
	}
}
