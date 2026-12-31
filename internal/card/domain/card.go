package domain

import (
	"time"

	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

var CardIDPrefix = "vcard"

var (
	ErrInvalidID               = customerrors.NewInternalServerError("empty id in virtual card")
	ErrUserIDRequired          = customerrors.NewBadRequestError("user id is required")
	ErrSubscriptionIDRequired  = customerrors.NewBadRequestError("subscription id is required")
	ErrProviderCardIDRequired  = customerrors.NewBadRequestError("provider card id is required")
	ErrInvalidStatus           = customerrors.NewBadRequestError("invalid virtual card status")
	ErrInvalidStatusTransition = customerrors.NewBadRequestError("invalid virtual card status transition")
)

// Status is the lifecycle state of a virtual card. A card is issued frozen and
// only becomes active when the user unfreezes it for a charge.
type Status string

const (
	StatusActive Status = "active"
	StatusFrozen Status = "frozen"
	StatusClosed Status = "closed"
)

func (s Status) IsValid() bool {
	return s == StatusActive || s == StatusFrozen || s == StatusClosed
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

// VirtualCard is a subscription's virtual card. It stores only the provider's
// card identifier and a status. Card numbers, CVVs and one-time codes are
// never stored, returned or logged.
type VirtualCard struct {
	id             string
	userID         string
	subscriptionID string
	providerCardID string
	status         Status
	createdAt      time.Time
	updatedAt      *time.Time
}

// NewVirtualCard issues a card record in the frozen state.
func NewVirtualCard(id, userID, subscriptionID, providerCardID string) (*VirtualCard, error) {
	if id == "" {
		return nil, ErrInvalidID
	}
	if userID == "" {
		return nil, ErrUserIDRequired
	}
	if subscriptionID == "" {
		return nil, ErrSubscriptionIDRequired
	}
	if providerCardID == "" {
		return nil, ErrProviderCardIDRequired
	}

	return &VirtualCard{
		id:             id,
		userID:         userID,
		subscriptionID: subscriptionID,
		providerCardID: providerCardID,
		status:         StatusFrozen,
		createdAt:      time.Now().UTC(),
	}, nil
}

// ReconstituteVirtualCard rebuilds a card loaded from storage.
func ReconstituteVirtualCard(
	id, userID, subscriptionID, providerCardID, status string,
	createdAt time.Time,
	updatedAt *time.Time,
) (*VirtualCard, error) {
	if id == "" {
		return nil, ErrInvalidID
	}
	if providerCardID == "" {
		return nil, ErrProviderCardIDRequired
	}
	parsedStatus, err := ParseStatus(status)
	if err != nil {
		return nil, err
	}

	return &VirtualCard{
		id:             id,
		userID:         userID,
		subscriptionID: subscriptionID,
		providerCardID: providerCardID,
		status:         parsedStatus,
		createdAt:      createdAt,
		updatedAt:      updatedAt,
	}, nil
}

func (c *VirtualCard) ID() string             { return c.id }
func (c *VirtualCard) UserID() string         { return c.userID }
func (c *VirtualCard) SubscriptionID() string { return c.subscriptionID }
func (c *VirtualCard) ProviderCardID() string { return c.providerCardID }
func (c *VirtualCard) Status() Status         { return c.status }
func (c *VirtualCard) CreatedAt() time.Time   { return c.createdAt }
func (c *VirtualCard) UpdatedAt() *time.Time  { return c.updatedAt }

func (c *VirtualCard) Freeze() error {
	if c.status == StatusClosed {
		return ErrInvalidStatusTransition
	}
	c.status = StatusFrozen
	now := time.Now().UTC()
	c.updatedAt = &now
	return nil
}

func (c *VirtualCard) Unfreeze() error {
	if c.status == StatusClosed {
		return ErrInvalidStatusTransition
	}
	c.status = StatusActive
	now := time.Now().UTC()
	c.updatedAt = &now
	return nil
}

func (c *VirtualCard) Close() error {
	if c.status == StatusClosed {
		return ErrInvalidStatusTransition
	}
	c.status = StatusClosed
	now := time.Now().UTC()
	c.updatedAt = &now
	return nil
}
