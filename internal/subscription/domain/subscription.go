package domain

import (
	"strings"
	"time"

	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

var SubscriptionIDPrefix = "sub"

var (
	ErrInvalidID            = customerrors.NewInternalServerError("empty id in subscription")
	ErrUserIDRequired       = customerrors.NewBadRequestError("user id is required")
	ErrNameRequired         = customerrors.NewBadRequestError("name is required")
	ErrNameTooLong          = customerrors.NewBadRequestError("name is too long")
	ErrInvalidBillingCycle  = customerrors.NewBadRequestError("billing_cycle must be monthly or yearly")
	ErrInvalidBillingDate   = customerrors.NewBadRequestError("next_billing_date must be a valid date (YYYY-MM-DD)")
	ErrInvalidCurrency      = customerrors.NewBadRequestError("currency must be USD")
	ErrInvalidStatus        = customerrors.NewBadRequestError("invalid subscription status")
	ErrCardIDRequired       = customerrors.NewBadRequestError("card_id is required")
	ErrSubscriptionNotFound = customerrors.NewNotFoundError("subscription not found")
)

type BillingCycle string

const (
	Monthly BillingCycle = "monthly"
	Yearly  BillingCycle = "yearly"
)

func (c BillingCycle) IsValid() bool {
	return c == Monthly || c == Yearly
}

func (c BillingCycle) Value() string {
	return string(c)
}

func ParseBillingCycle(value string) (BillingCycle, error) {
	cycle := BillingCycle(strings.ToLower(strings.TrimSpace(value)))
	if !cycle.IsValid() {
		return "", ErrInvalidBillingCycle
	}
	return cycle, nil
}

type Status string

const (
	Active    Status = "active"
	Paused    Status = "paused"
	Cancelled Status = "cancelled"
)

func (s Status) IsValid() bool {
	return s == Active || s == Paused || s == Cancelled
}

func (s Status) Value() string {
	return string(s)
}

func ParseStatus(value string) (Status, error) {
	status := Status(value)
	if !status.IsValid() {
		return "", ErrInvalidStatus
	}
	return status, nil
}

// Subscription is a user's subscription or free trial. amount is money in
// minor units with a USD currency. nextBillingDate is a calendar date.
type Subscription struct {
	id              string
	userID          string
	name            string
	amount          shareddomain.Money
	billingCycle    BillingCycle
	nextBillingDate time.Time
	isTrial         bool
	status          Status
	cardID          *string
	createdAt       time.Time
	updatedAt       *time.Time
}

// NewSubscription creates a subscription. The status always starts as active.
func NewSubscription(
	id, userID, name string,
	amount shareddomain.Money,
	cycle BillingCycle,
	nextBillingDate time.Time,
	isTrial bool,
) (*Subscription, error) {
	if id == "" {
		return nil, ErrInvalidID
	}
	if userID == "" {
		return nil, ErrUserIDRequired
	}
	validName, err := validateName(name)
	if err != nil {
		return nil, err
	}
	if amount.IsZero() || amount.Currency() != shareddomain.CurrencyUSD {
		return nil, ErrInvalidCurrency
	}
	if !cycle.IsValid() {
		return nil, ErrInvalidBillingCycle
	}
	date, err := normalizeDate(nextBillingDate)
	if err != nil {
		return nil, ErrInvalidBillingDate
	}

	return &Subscription{
		id:              id,
		userID:          userID,
		name:            validName,
		amount:          amount,
		billingCycle:    cycle,
		nextBillingDate: date,
		isTrial:         isTrial,
		status:          Active,
		createdAt:       time.Now().UTC(),
	}, nil
}

// ReconstituteSubscription rebuilds a subscription loaded from storage.
func ReconstituteSubscription(
	id, userID, name string,
	amountMinor int64,
	currency string,
	cycle string,
	nextBillingDate time.Time,
	isTrial bool,
	status string,
	createdAt time.Time,
	updatedAt *time.Time,
	cardID *string,
) (*Subscription, error) {
	if id == "" {
		return nil, ErrInvalidID
	}
	validName, err := validateName(name)
	if err != nil {
		return nil, err
	}
	amount, err := shareddomain.ReconstituteMoney(amountMinor, currency)
	if err != nil {
		return nil, err
	}
	parsedCycle, err := ParseBillingCycle(cycle)
	if err != nil {
		return nil, err
	}
	date, err := normalizeDate(nextBillingDate)
	if err != nil {
		return nil, ErrInvalidBillingDate
	}
	parsedStatus, err := ParseStatus(status)
	if err != nil {
		return nil, err
	}

	return &Subscription{
		id:              id,
		userID:          userID,
		name:            validName,
		amount:          amount,
		billingCycle:    parsedCycle,
		nextBillingDate: date,
		isTrial:         isTrial,
		status:          parsedStatus,
		cardID:          cardID,
		createdAt:       createdAt,
		updatedAt:       updatedAt,
	}, nil
}

func (s *Subscription) ID() string                 { return s.id }
func (s *Subscription) UserID() string             { return s.userID }
func (s *Subscription) Name() string               { return s.name }
func (s *Subscription) Amount() shareddomain.Money { return s.amount }
func (s *Subscription) BillingCycle() BillingCycle { return s.billingCycle }
func (s *Subscription) NextBillingDate() time.Time { return s.nextBillingDate }
func (s *Subscription) IsTrial() bool              { return s.isTrial }
func (s *Subscription) Status() Status             { return s.status }
func (s *Subscription) CardID() *string            { return s.cardID }
func (s *Subscription) CreatedAt() time.Time       { return s.createdAt }
func (s *Subscription) UpdatedAt() *time.Time      { return s.updatedAt }

// AssignCard attaches a virtual card to the subscription.
func (s *Subscription) AssignCard(cardID string) error {
	cardID = strings.TrimSpace(cardID)
	if cardID == "" {
		return ErrCardIDRequired
	}
	s.cardID = &cardID
	now := time.Now().UTC()
	s.updatedAt = &now
	return nil
}

func validateName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", ErrNameRequired
	}
	if len(name) > 100 {
		return "", ErrNameTooLong
	}
	return name, nil
}

func normalizeDate(date time.Time) (time.Time, error) {
	if date.IsZero() {
		return time.Time{}, ErrInvalidBillingDate
	}
	utc := date.UTC()
	return time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC), nil
}
