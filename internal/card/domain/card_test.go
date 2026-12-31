package domain

import (
	"errors"
	"testing"
	"time"
)

func TestNewVirtualCard(t *testing.T) {
	t.Parallel()

	card, err := NewVirtualCard("vcard-1", "usr-1", "sub-1", "provider-card-1")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if card.ID() != "vcard-1" || card.UserID() != "usr-1" || card.SubscriptionID() != "sub-1" {
		t.Errorf("unexpected identifiers: %+v", card)
	}
	if card.ProviderCardID() != "provider-card-1" {
		t.Errorf("ProviderCardID = %q, want provider-card-1", card.ProviderCardID())
	}
	if card.Status() != StatusFrozen {
		t.Errorf("Status = %q, want frozen on issue", card.Status())
	}
}

func TestNewVirtualCard_Validation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		id             string
		userID         string
		subscriptionID string
		providerCardID string
		expectedErr    error
	}{
		{"empty id", "", "usr-1", "sub-1", "provider-card-1", ErrInvalidID},
		{"empty user", "vcard-1", "", "sub-1", "provider-card-1", ErrUserIDRequired},
		{"empty subscription", "vcard-1", "usr-1", "", "provider-card-1", ErrSubscriptionIDRequired},
		{"empty provider card", "vcard-1", "usr-1", "sub-1", "", ErrProviderCardIDRequired},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewVirtualCard(tt.id, tt.userID, tt.subscriptionID, tt.providerCardID)
			if !errors.Is(err, tt.expectedErr) {
				t.Fatalf("expected %v, got %v", tt.expectedErr, err)
			}
		})
	}
}

func TestVirtualCard_StatusTransitions(t *testing.T) {
	t.Parallel()

	card, err := NewVirtualCard("vcard-1", "usr-1", "sub-1", "provider-card-1")
	if err != nil {
		t.Fatalf("NewVirtualCard: %v", err)
	}

	if err := card.Unfreeze(); err != nil {
		t.Fatalf("Unfreeze: %v", err)
	}
	if card.Status() != StatusActive {
		t.Errorf("Status = %q, want active", card.Status())
	}

	if err := card.Freeze(); err != nil {
		t.Fatalf("Freeze: %v", err)
	}
	if card.Status() != StatusFrozen {
		t.Errorf("Status = %q, want frozen", card.Status())
	}

	if err := card.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := card.Unfreeze(); !errors.Is(err, ErrInvalidStatusTransition) {
		t.Errorf("expected ErrInvalidStatusTransition, got %v", err)
	}
	if err := card.Freeze(); !errors.Is(err, ErrInvalidStatusTransition) {
		t.Errorf("expected ErrInvalidStatusTransition, got %v", err)
	}
}

func TestReconstituteVirtualCard_InvalidStatus(t *testing.T) {
	t.Parallel()

	_, err := ReconstituteVirtualCard("vcard-1", "usr-1", "sub-1", "provider-card-1", "lost", time.Now(), nil)
	if !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("expected ErrInvalidStatus, got %v", err)
	}
}
