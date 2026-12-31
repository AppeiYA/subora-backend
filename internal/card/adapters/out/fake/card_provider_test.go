package fake

import (
	"context"
	"errors"
	"testing"

	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
)

func TestCardProvider_Lifecycle(t *testing.T) {
	t.Parallel()

	provider := NewCardProvider()
	ctx := context.Background()

	issued, err := provider.Issue(ctx, cardout.IssueCardRequest{UserID: "usr-1", SubscriptionID: "sub-1"})
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if issued.ProviderCardID == "" || issued.Status != "frozen" {
		t.Fatalf("unexpected issued card: %+v", issued)
	}

	amount, err := shareddomain.NewMoney(1500, "USD")
	if err != nil {
		t.Fatalf("NewMoney: %v", err)
	}
	if err := provider.TopUp(ctx, issued.ProviderCardID, amount); err != nil {
		t.Fatalf("TopUp: %v", err)
	}

	if err := provider.Unfreeze(ctx, issued.ProviderCardID); err != nil {
		t.Fatalf("Unfreeze: %v", err)
	}

	got, err := provider.Get(ctx, issued.ProviderCardID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Status != "active" || got.BalanceMinor != 1500 {
		t.Errorf("got status=%q balance=%d, want active/1500", got.Status, got.BalanceMinor)
	}

	if err := provider.Freeze(ctx, issued.ProviderCardID); err != nil {
		t.Fatalf("Freeze: %v", err)
	}
	got, _ = provider.Get(ctx, issued.ProviderCardID)
	if got.Status != "frozen" {
		t.Errorf("Status = %q, want frozen", got.Status)
	}

	if _, err := provider.Get(ctx, "missing"); !errors.Is(err, cardout.ErrProviderCardNotFound) {
		t.Errorf("expected ErrProviderCardNotFound, got %v", err)
	}
}
