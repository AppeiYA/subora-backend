package domain

import (
	"time"

	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

var CardOrderIDPrefix = "cord"

var (
	ErrOrderInvalidID           = customerrors.NewInternalServerError("empty id in card order")
	ErrOrderUserIDRequired      = customerrors.NewBadRequestError("user id is required")
	ErrOrderAmountInvalid       = customerrors.NewBadRequestError("amount_minor must be greater than zero")
	ErrOrderInvalidPurpose      = customerrors.NewBadRequestError("invalid card order purpose")
	ErrOrderInvalidStatus       = customerrors.NewBadRequestError("invalid card order status")
	ErrOrderIdempotencyRequired = customerrors.NewBadRequestError("idempotency key is required")
	ErrOrderProviderIDRequired  = customerrors.NewBadRequestError("provider payment id is required")
	ErrOrderNotFound            = customerrors.NewNotFoundError("card order not found")
)

// Purpose says what a payment buys: a new card or a top-up of an existing one.
type Purpose string

const (
	PurposeCard  Purpose = "card"
	PurposeTopup Purpose = "topup"
)

func (p Purpose) IsValid() bool {
	return p == PurposeCard || p == PurposeTopup
}

func (p Purpose) Value() string {
	return string(p)
}

// OrderStatus follows the Vibed payment statuses. Pending is local and means
// the provider payment has not been created yet.
type OrderStatus string

const (
	OrderPending    OrderStatus = "pending"
	OrderWaiting    OrderStatus = "waiting"
	OrderPaid       OrderStatus = "paid"
	OrderProcessing OrderStatus = "processing"
	OrderCompleted  OrderStatus = "completed"
	OrderFailed     OrderStatus = "failed"
	OrderExpired    OrderStatus = "expired"
	OrderUnderpaid  OrderStatus = "underpaid"
)

func (s OrderStatus) IsValid() bool {
	switch s {
	case OrderPending, OrderWaiting, OrderPaid, OrderProcessing,
		OrderCompleted, OrderFailed, OrderExpired, OrderUnderpaid:
		return true
	default:
		return false
	}
}

func (s OrderStatus) IsFinal() bool {
	return s == OrderCompleted || s == OrderFailed || s == OrderExpired || s == OrderUnderpaid
}

func (s OrderStatus) Value() string {
	return string(s)
}

func ParseOrderStatus(value string) (OrderStatus, error) {
	status := OrderStatus(value)
	if !status.IsValid() {
		return "", ErrOrderInvalidStatus
	}
	return status, nil
}

// CardOrder is a customer payment for a new card or a top-up. It belongs to
// one user and keeps the idempotency key used for the provider call.
type CardOrder struct {
	id                string
	userID            string
	providerPaymentID string
	purpose           Purpose
	amountMinor       int64
	status            OrderStatus
	idempotencyKey    string
	cardID            *string
	createdAt         time.Time
	updatedAt         *time.Time
}

func NewCardOrder(id, userID string, purpose Purpose, amountMinor int64, idempotencyKey string) (*CardOrder, error) {
	if id == "" {
		return nil, ErrOrderInvalidID
	}
	if userID == "" {
		return nil, ErrOrderUserIDRequired
	}
	if !purpose.IsValid() {
		return nil, ErrOrderInvalidPurpose
	}
	if amountMinor <= 0 {
		return nil, ErrOrderAmountInvalid
	}
	if idempotencyKey == "" {
		return nil, ErrOrderIdempotencyRequired
	}

	return &CardOrder{
		id:             id,
		userID:         userID,
		purpose:        purpose,
		amountMinor:    amountMinor,
		status:         OrderPending,
		idempotencyKey: idempotencyKey,
		createdAt:      time.Now().UTC(),
	}, nil
}

func ReconstituteCardOrder(
	id, userID, providerPaymentID string,
	purpose Purpose,
	amountMinor int64,
	status OrderStatus,
	idempotencyKey string,
	cardID *string,
	createdAt time.Time,
	updatedAt *time.Time,
) (*CardOrder, error) {
	if id == "" {
		return nil, ErrOrderInvalidID
	}
	if userID == "" {
		return nil, ErrOrderUserIDRequired
	}
	if !purpose.IsValid() {
		return nil, ErrOrderInvalidPurpose
	}
	if amountMinor <= 0 {
		return nil, ErrOrderAmountInvalid
	}
	if !status.IsValid() {
		return nil, ErrOrderInvalidStatus
	}
	if idempotencyKey == "" {
		return nil, ErrOrderIdempotencyRequired
	}

	return &CardOrder{
		id:                id,
		userID:            userID,
		providerPaymentID: providerPaymentID,
		purpose:           purpose,
		amountMinor:       amountMinor,
		status:            status,
		idempotencyKey:    idempotencyKey,
		cardID:            cardID,
		createdAt:         createdAt,
		updatedAt:         updatedAt,
	}, nil
}

func (o *CardOrder) ID() string                { return o.id }
func (o *CardOrder) UserID() string            { return o.userID }
func (o *CardOrder) ProviderPaymentID() string { return o.providerPaymentID }
func (o *CardOrder) Purpose() Purpose          { return o.purpose }
func (o *CardOrder) AmountMinor() int64        { return o.amountMinor }
func (o *CardOrder) Status() OrderStatus       { return o.status }
func (o *CardOrder) IdempotencyKey() string    { return o.idempotencyKey }
func (o *CardOrder) CardID() *string           { return o.cardID }
func (o *CardOrder) CreatedAt() time.Time      { return o.createdAt }
func (o *CardOrder) UpdatedAt() *time.Time     { return o.updatedAt }

func (o *CardOrder) touch() {
	now := time.Now().UTC()
	o.updatedAt = &now
}

func (o *CardOrder) SetProviderPaymentID(providerPaymentID string) error {
	if providerPaymentID == "" {
		return ErrOrderProviderIDRequired
	}
	if o.providerPaymentID == providerPaymentID {
		return nil
	}
	o.providerPaymentID = providerPaymentID
	o.touch()
	return nil
}

func (o *CardOrder) SetStatus(status OrderStatus) error {
	if !status.IsValid() {
		return ErrOrderInvalidStatus
	}
	if o.status == status {
		return nil
	}
	if o.status.IsFinal() && status != o.status {
		return ErrOrderInvalidStatus
	}
	o.status = status
	o.touch()
	return nil
}

// SetStatusForce updates the status even from a final state. Use it only for
// webhook updates that arrive out of order.
func (o *CardOrder) SetStatusForce(status OrderStatus) error {
	if !status.IsValid() {
		return ErrOrderInvalidStatus
	}
	if o.status == status {
		return nil
	}
	o.status = status
	o.touch()
	return nil
}

func (o *CardOrder) SetCardID(cardID string) error {
	if cardID == "" {
		return customerrors.NewBadRequestError("card id is required")
	}
	o.cardID = &cardID
	o.touch()
	return nil
}
