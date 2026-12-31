package shareddomain

import (
	"errors"
	"strconv"
	"strings"

	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

// CurrencyUSD is the only currency Subora accepts. Amounts are always stored
// as int64 minor units (cents for USD). Floats are never used for money.
const CurrencyUSD = "USD"

var (
	ErrInvalidAmount       = customerrors.NewBadRequestError("amount_minor must be greater than zero")
	ErrUnsupportedCurrency = customerrors.NewBadRequestError("currency must be USD")
)

// Money is an amount in minor units together with its currency.
type Money struct {
	amountMinor int64
	currency    string
}

func NewMoney(amountMinor int64, currency string) (Money, error) {
	if amountMinor <= 0 {
		return Money{}, ErrInvalidAmount
	}
	if strings.ToUpper(strings.TrimSpace(currency)) != CurrencyUSD {
		return Money{}, ErrUnsupportedCurrency
	}
	return Money{amountMinor: amountMinor, currency: CurrencyUSD}, nil
}

// ReconstituteMoney rebuilds a Money value loaded from storage.
func ReconstituteMoney(amountMinor int64, currency string) (Money, error) {
	return NewMoney(amountMinor, currency)
}

func (m Money) AmountMinor() int64 {
	return m.amountMinor
}

func (m Money) Currency() string {
	return m.currency
}

func (m Money) IsZero() bool {
	return m.amountMinor == 0 && m.currency == ""
}

var ErrInvalidDecimalUSD = errors.New("invalid USD decimal amount")

// ParseDecimalUSD converts a decimal USD string such as "105.72" or "-12.5"
// into int64 cents without using floats. More than two decimal places are
// rejected.
func ParseDecimalUSD(value string) (int64, error) {
	s := strings.TrimSpace(value)
	if s == "" {
		return 0, ErrInvalidDecimalUSD
	}
	sign := int64(1)
	if s[0] == '-' {
		sign = -1
		s = s[1:]
	} else if s[0] == '+' {
		s = s[1:]
	}
	if s == "" {
		return 0, ErrInvalidDecimalUSD
	}

	wholePart, fracPart, hasDot := strings.Cut(s, ".")
	if hasDot {
		if fracPart == "" || len(fracPart) > 2 {
			return 0, ErrInvalidDecimalUSD
		}
	}
	if wholePart == "" {
		return 0, ErrInvalidDecimalUSD
	}
	whole, err := strconv.ParseInt(wholePart, 10, 64)
	if err != nil || whole < 0 {
		return 0, ErrInvalidDecimalUSD
	}
	frac := int64(0)
	if fracPart != "" {
		if len(fracPart) == 1 {
			fracPart += "0"
		}
		for _, ch := range fracPart {
			if ch < '0' || ch > '9' {
				return 0, ErrInvalidDecimalUSD
			}
		}
		frac, err = strconv.ParseInt(fracPart, 10, 64)
		if err != nil {
			return 0, ErrInvalidDecimalUSD
		}
	}
	minor := whole*100 + frac
	return sign * minor, nil
}

// FormatDecimalUSD formats int64 cents as a decimal USD string such as
// "105.72". The sign is kept for negative amounts.
func FormatDecimalUSD(amountMinor int64) string {
	sign := ""
	if amountMinor < 0 {
		sign = "-"
		amountMinor = -amountMinor
	}
	whole := amountMinor / 100
	frac := amountMinor % 100
	fracStr := strconv.FormatInt(frac, 10)
	if len(fracStr) == 1 {
		fracStr = "0" + fracStr
	}
	return sign + strconv.FormatInt(whole, 10) + "." + fracStr
}
