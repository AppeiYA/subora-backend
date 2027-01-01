package domain

import (
	"errors"
	"testing"
	"time"

	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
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

func TestReconstituteVirtualCard_ValidationAndSafeMessages(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC()
	valid, err := ReconstituteVirtualCard("vcard-1", "usr-1", "provider-card-1", "frozen", "4242", now, &now)
	if err != nil {
		t.Fatalf("valid reconstitution failed: %v", err)
	}
	if valid.UserID() != "usr-1" || valid.Last4() != "4242" || valid.Status() != StatusFrozen {
		t.Fatalf("reconstituted card = %+v", valid)
	}

	cases := []struct {
		name         string
		id           string
		userID       string
		providerID   string
		status       string
		last4        string
		want         error
		wantCode     int
		wantSafeText string
	}{
		{"empty id", "", "usr-1", "pp_1", "active", "", ErrInvalidID, 500, "internal server error"},
		{"empty user id", "vcard-1", "", "pp_1", "active", "", ErrUserIDRequired, 400, "user id is required"},
		{"empty provider card id", "vcard-1", "usr-1", "", "active", "", ErrProviderCardIDRequired, 400, "provider card id is required"},
		{"unknown status", "vcard-1", "usr-1", "pp_1", "bogus", "", ErrInvalidStatus, 400, "invalid virtual card status"},
		{"bad last4", "vcard-1", "usr-1", "pp_1", "active", "12a4", ErrInvalidLast4, 400, "last4 must be four digits"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := ReconstituteVirtualCard(tc.id, tc.userID, tc.providerID, tc.status, tc.last4, now, nil)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			var ce *customerrors.CustomError
			if !errors.As(err, &ce) || ce.Code != tc.wantCode || ce.Message != tc.wantSafeText {
				t.Fatalf("error = %+v, want code %d message %q", ce, tc.wantCode, tc.wantSafeText)
			}
		})
	}

	if ErrInvalidID.Message != "internal server error" {
		t.Fatalf("ErrInvalidID must never leak internal field details, got %q", ErrInvalidID.Message)
	}
}

func TestIsValidLast4(t *testing.T) {
	t.Parallel()

	for _, ok := range []string{"0000", "4242", "9999"} {
		if !IsValidLast4(ok) {
			t.Errorf("IsValidLast4(%q) = false, want true", ok)
		}
	}
	for _, bad := range []string{"", "123", "12345", "12a4", "abcd", "12 4", "\n123", "１２３４", "€12"} {
		if IsValidLast4(bad) {
			t.Errorf("IsValidLast4(%q) = true, want false", bad)
		}
	}

	card, _ := NewVirtualCard("vcard-1", "usr-1", "provider-card-1")
	if err := card.SetLast4("4242"); err != nil {
		t.Fatal(err)
	}
	if err := card.SetLast4(""); err != nil || card.Last4() != "" {
		t.Fatalf("SetLast4(\"\") = %v, last4=%q, want cleared", err, card.Last4())
	}
}
