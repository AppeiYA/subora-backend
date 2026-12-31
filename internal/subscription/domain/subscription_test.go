package domain

import (
	"errors"
	"strings"
	"testing"
	"time"

	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
)

func usd(t *testing.T, amount int64) shareddomain.Money {
	t.Helper()
	money, err := shareddomain.NewMoney(amount, "USD")
	if err != nil {
		t.Fatalf("NewMoney: %v", err)
	}
	return money
}

func date(t *testing.T) time.Time {
	t.Helper()
	parsed, err := time.Parse("2006-01-02", "2027-01-15")
	if err != nil {
		t.Fatalf("time.Parse: %v", err)
	}
	return parsed
}

func TestNewSubscription(t *testing.T) {
	t.Parallel()

	sub, err := NewSubscription("sub-1", "usr-1", "  Streaming Plan  ", usd(t, 1999), Monthly, date(t), false)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if sub.ID() != "sub-1" {
		t.Errorf("ID = %q, want sub-1", sub.ID())
	}
	if sub.UserID() != "usr-1" {
		t.Errorf("UserID = %q, want usr-1", sub.UserID())
	}
	if sub.Name() != "Streaming Plan" {
		t.Errorf("Name = %q, want trimmed name", sub.Name())
	}
	if sub.Amount().AmountMinor() != 1999 || sub.Amount().Currency() != shareddomain.CurrencyUSD {
		t.Errorf("Amount = %d %s, want 1999 USD", sub.Amount().AmountMinor(), sub.Amount().Currency())
	}
	if sub.BillingCycle() != Monthly {
		t.Errorf("BillingCycle = %q, want monthly", sub.BillingCycle())
	}
	if got := sub.NextBillingDate().Format("2006-01-02"); got != "2027-01-15" {
		t.Errorf("NextBillingDate = %q, want 2027-01-15", got)
	}
	if sub.Status() != Active {
		t.Errorf("Status = %q, want active", sub.Status())
	}
	if sub.IsTrial() {
		t.Error("expected IsTrial false")
	}
}

func TestNewSubscription_Trial(t *testing.T) {
	t.Parallel()

	sub, err := NewSubscription("sub-1", "usr-1", "Trial", usd(t, 999), Yearly, date(t), true)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if !sub.IsTrial() {
		t.Error("expected IsTrial true")
	}
	if sub.BillingCycle() != Yearly {
		t.Errorf("BillingCycle = %q, want yearly", sub.BillingCycle())
	}
}

func TestNewSubscription_Validation(t *testing.T) {
	t.Parallel()

	money := usd(t, 1000)

	tests := []struct {
		name        string
		id          string
		userID      string
		subName     string
		amount      shareddomain.Money
		cycle       BillingCycle
		nextDate    time.Time
		expectedErr error
	}{
		{"empty id", "", "usr-1", "Plan", money, Monthly, date(t), ErrInvalidID},
		{"empty user id", "sub-1", "", "Plan", money, Monthly, date(t), ErrUserIDRequired},
		{"empty name", "sub-1", "usr-1", "", money, Monthly, date(t), ErrNameRequired},
		{"blank name", "sub-1", "usr-1", "   ", money, Monthly, date(t), ErrNameRequired},
		{"long name", "sub-1", "usr-1", strings.Repeat("a", 101), money, Monthly, date(t), ErrNameTooLong},
		{"zero amount", "sub-1", "usr-1", "Plan", shareddomain.Money{}, Monthly, date(t), ErrInvalidCurrency},
		{"invalid cycle", "sub-1", "usr-1", "Plan", money, BillingCycle("weekly"), date(t), ErrInvalidBillingCycle},
		{"zero date", "sub-1", "usr-1", "Plan", money, Monthly, time.Time{}, ErrInvalidBillingDate},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewSubscription(tt.id, tt.userID, tt.subName, tt.amount, tt.cycle, tt.nextDate, false)
			if !errors.Is(err, tt.expectedErr) {
				t.Fatalf("expected %v, got %v", tt.expectedErr, err)
			}
		})
	}
}

func TestParseBillingCycle(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"monthly", "MONTHLY", " yearly "} {
		if _, err := ParseBillingCycle(value); err != nil {
			t.Errorf("ParseBillingCycle(%q): unexpected error %v", value, err)
		}
	}
	if _, err := ParseBillingCycle("weekly"); !errors.Is(err, ErrInvalidBillingCycle) {
		t.Errorf("expected ErrInvalidBillingCycle, got %v", err)
	}
}

func TestReconstituteSubscription_InvalidStatus(t *testing.T) {
	t.Parallel()

	_, err := ReconstituteSubscription(
		"sub-1", "usr-1", "Plan", 1000, "USD", "monthly", date(t), false, "bogus", time.Now(), nil, nil,
	)
	if !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("expected ErrInvalidStatus, got %v", err)
	}
}
