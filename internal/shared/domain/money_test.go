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

func TestParseDecimalUSD(t *testing.T) {
	t.Parallel()

	valid := map[string]int64{
		"105.72": 10572,
		"10":     1000,
		"10.5":   1050,
		"0.05":   5,
		"-12.5":  -1250,
		"-0.01":  -1,
		"0":      0,
	}
	for input, want := range valid {
		got, err := ParseDecimalUSD(input)
		if err != nil {
			t.Errorf("ParseDecimalUSD(%q): %v", input, err)
			continue
		}
		if got != want {
			t.Errorf("ParseDecimalUSD(%q) = %d, want %d", input, got, want)
		}
	}

	for _, input := range []string{"", "abc", "1.234", "1.", ".5", "1,50", "--1", "12.3.4"} {
		if _, err := ParseDecimalUSD(input); !errors.Is(err, ErrInvalidDecimalUSD) {
			t.Errorf("ParseDecimalUSD(%q) error = %v, want ErrInvalidDecimalUSD", input, err)
		}
	}
}

func TestFormatDecimalUSD(t *testing.T) {
	t.Parallel()

	cases := map[int64]string{10572: "105.72", 1000: "10.00", 1005: "10.05", -1250: "-12.50", 5: "0.05"}
	for input, want := range cases {
		if got := FormatDecimalUSD(input); got != want {
			t.Errorf("FormatDecimalUSD(%d) = %q, want %q", input, got, want)
		}
	}
}
