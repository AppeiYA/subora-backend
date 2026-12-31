package domain

import (
	"errors"
	"testing"
)

func TestNewCardOrder(t *testing.T) {
	t.Parallel()

	order, err := NewCardOrder("cord-1", "usr-1", PurposeCard, 1000, "idem-1")
	if err != nil {
		t.Fatalf("NewCardOrder: %v", err)
	}
	if order.Status() != OrderPending {
		t.Errorf("Status = %q, want pending", order.Status())
	}
	if order.Purpose() != PurposeCard || order.AmountMinor() != 1000 || order.IdempotencyKey() != "idem-1" {
		t.Errorf("unexpected order: %+v", order)
	}
	if order.ProviderPaymentID() != "" || order.CardID() != nil {
		t.Errorf("expected empty provider payment id and nil card id")
	}
}

func TestNewCardOrder_Validation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		id          string
		userID      string
		purpose     Purpose
		amountMinor int64
		key         string
		expectedErr error
	}{
		{"empty id", "", "usr-1", PurposeCard, 1000, "k", ErrOrderInvalidID},
		{"empty user", "cord-1", "", PurposeCard, 1000, "k", ErrOrderUserIDRequired},
		{"bad purpose", "cord-1", "usr-1", Purpose("other"), 1000, "k", ErrOrderInvalidPurpose},
		{"zero amount", "cord-1", "usr-1", PurposeCard, 0, "k", ErrOrderAmountInvalid},
		{"empty key", "cord-1", "usr-1", PurposeCard, 1000, "", ErrOrderIdempotencyRequired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewCardOrder(tt.id, tt.userID, tt.purpose, tt.amountMinor, tt.key)
			if !errors.Is(err, tt.expectedErr) {
				t.Fatalf("expected %v, got %v", tt.expectedErr, err)
			}
		})
	}
}

func TestCardOrder_Transitions(t *testing.T) {
	t.Parallel()

	order, _ := NewCardOrder("cord-1", "usr-1", PurposeCard, 1000, "idem-1")
	if err := order.SetProviderPaymentID("pay_1"); err != nil {
		t.Fatalf("SetProviderPaymentID: %v", err)
	}
	if err := order.SetStatus(OrderCompleted); err != nil {
		t.Fatalf("SetStatus completed: %v", err)
	}
	if err := order.SetStatus(OrderFailed); !errors.Is(err, ErrOrderInvalidStatus) {
		t.Fatalf("expected ErrOrderInvalidStatus, got %v", err)
	}
	if err := order.SetCardID("vcard-1"); err != nil {
		t.Fatalf("SetCardID: %v", err)
	}
	if order.CardID() == nil || *order.CardID() != "vcard-1" {
		t.Fatalf("CardID = %v, want vcard-1", order.CardID())
	}
}
