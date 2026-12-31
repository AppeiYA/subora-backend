package shareddomain

import (
	"errors"
	"testing"
)

func TestNewMoney(t *testing.T) {
	t.Parallel()

	t.Run("valid USD amount", func(t *testing.T) {
		t.Parallel()
		money, err := NewMoney(1299, "USD")
		if err != nil {
			t.Fatalf("expected nil error, got %v", err)
		}
		if money.AmountMinor() != 1299 {
			t.Errorf("AmountMinor = %d, want 1299", money.AmountMinor())
		}
		if money.Currency() != CurrencyUSD {
			t.Errorf("Currency = %q, want %q", money.Currency(), CurrencyUSD)
		}
	})

	t.Run("lowercase currency is normalized", func(t *testing.T) {
		t.Parallel()
		money, err := NewMoney(500, " usd ")
		if err != nil {
			t.Fatalf("expected nil error, got %v", err)
		}
		if money.Currency() != CurrencyUSD {
			t.Errorf("Currency = %q, want %q", money.Currency(), CurrencyUSD)
		}
	})

	t.Run("zero amount is rejected", func(t *testing.T) {
		t.Parallel()
		if _, err := NewMoney(0, "USD"); !errors.Is(err, ErrInvalidAmount) {
			t.Fatalf("expected ErrInvalidAmount, got %v", err)
		}
	})

	t.Run("negative amount is rejected", func(t *testing.T) {
		t.Parallel()
		if _, err := NewMoney(-1, "USD"); !errors.Is(err, ErrInvalidAmount) {
			t.Fatalf("expected ErrInvalidAmount, got %v", err)
		}
	})

	t.Run("non-USD currency is rejected", func(t *testing.T) {
		t.Parallel()
		if _, err := NewMoney(1000, "NGN"); !errors.Is(err, ErrUnsupportedCurrency) {
			t.Fatalf("expected ErrUnsupportedCurrency, got %v", err)
		}
	})
}
