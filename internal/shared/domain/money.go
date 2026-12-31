package shareddomain

import (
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
