package domain

import (
	"errors"
	"testing"
	"time"
)

func TestNewVirtualCard(t *testing.T) {
	t.Parallel()

	card, err := NewVirtualCard("vcard-1", "usr-1", "provider-card-1")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if card.ID() != "vcard-1" || card.UserID() != "usr-1" {
		t.Errorf("unexpected identifiers: %+v", card)
	}
	if card.ProviderCardID() != "provider-card-1" {
		t.Errorf("ProviderCardID = %q, want provider-card-1", card.ProviderCardID())
	}
	if card.Status() != StatusPending {
		t.Errorf("Status = %q, want pending on issue", card.Status())
	}
	if card.Last4() != "" {
		t.Errorf("Last4 = %q, want empty", card.Last4())
	}
}

func TestNewVirtualCard_Validation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		id             string
		userID         string
		providerCardID string
		expectedErr    error
	}{
		{"empty id", "", "usr-1", "provider-card-1", ErrInvalidID},
		{"empty user", "vcard-1", "", "provider-card-1", ErrUserIDRequired},
		{"empty provider card", "vcard-1", "usr-1", "", ErrProviderCardIDRequired},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewVirtualCard(tt.id, tt.userID, tt.providerCardID)
			if !errors.Is(err, tt.expectedErr) {
				t.Fatalf("expected %v, got %v", tt.expectedErr, err)
			}
		})
	}
}

func TestVirtualCard_StatusTransitions(t *testing.T) {
	t.Parallel()

	card, err := NewVirtualCard("vcard-1", "usr-1", "provider-card-1")
	if err != nil {
		t.Fatalf("NewVirtualCard: %v", err)
	}
	if err := card.Unfreeze(); !errors.Is(err, ErrInvalidStatusTransition) {
		t.Fatalf("Unfreeze pending: expected ErrInvalidStatusTransition, got %v", err)
	}

	if err := card.Freeze(); err != nil {
		t.Fatalf("Freeze: %v", err)
	}
	if card.Status() != StatusFrozen {
		t.Errorf("Status = %q, want frozen", card.Status())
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

func TestVirtualCard_Fail(t *testing.T) {
	t.Parallel()

	card, _ := NewVirtualCard("vcard-1", "usr-1", "provider-card-1")
	if err := card.Fail(); err != nil {
		t.Fatalf("Fail: %v", err)
	}
	if card.Status() != StatusFailed {
		t.Errorf("Status = %q, want failed", card.Status())
	}
	if err := card.Freeze(); !errors.Is(err, ErrInvalidStatusTransition) {
		t.Errorf("expected ErrInvalidStatusTransition, got %v", err)
	}
}

func TestVirtualCard_Last4(t *testing.T) {
	t.Parallel()

	card, _ := NewVirtualCard("vcard-1", "usr-1", "provider-card-1")
	if err := card.SetLast4("4242"); err != nil {
		t.Fatalf("SetLast4: %v", err)
	}
	if card.Last4() != "4242" {
		t.Errorf("Last4 = %q, want 4242", card.Last4())
	}
	for _, bad := range []string{"42", "abcd", "42424"} {
		if err := card.SetLast4(bad); !errors.Is(err, ErrInvalidLast4) {
			t.Errorf("SetLast4(%q) error = %v, want ErrInvalidLast4", bad, err)
		}
	}
}

func TestReconstituteVirtualCard_InvalidStatus(t *testing.T) {
	t.Parallel()

	_, err := ReconstituteVirtualCard("vcard-1", "usr-1", "provider-card-1", "lost", "", time.Now(), nil)
	if !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("expected ErrInvalidStatus, got %v", err)
	}
}
