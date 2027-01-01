package domain

import (
	"time"

	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

var CardIDPrefix = "vcard"

var (
	ErrInvalidID               = customerrors.NewInternalServerError("internal server error")
	ErrUserIDRequired          = customerrors.NewBadRequestError("user id is required")
	ErrProviderCardIDRequired  = customerrors.NewBadRequestError("provider card id is required")
	ErrInvalidStatus           = customerrors.NewBadRequestError("invalid virtual card status")
	ErrInvalidStatusTransition = customerrors.NewBadRequestError("invalid virtual card status transition")
	ErrInvalidLast4            = customerrors.NewBadRequestError("last4 must be four digits")
	ErrCardNotFound            = customerrors.NewNotFoundError("card not found")
)

// Status is the lifecycle state of a virtual card. A card starts as pending,
// is frozen as soon as it is issued, and only becomes active when the user
// unfreezes it.
type Status string

const (
	StatusPending Status = "pending"
	StatusActive  Status = "active"
	StatusFrozen  Status = "frozen"
	StatusFailed  Status = "failed"
	StatusClosed  Status = "closed"
)

func (s Status) IsValid() bool {
	return s == StatusPending || s == StatusActive || s == StatusFrozen ||
		s == StatusFailed || s == StatusClosed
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

// VirtualCard is a user's virtual card. It stores only the provider's card
// identifier, a status and the last four digits. Card numbers, CVVs and
// one-time codes are never stored, returned or logged.
type VirtualCard struct {
	id             string
	userID         string
	providerCardID string
	status         Status
	last4          string
	createdAt      time.Time
	updatedAt      *time.Time
}

// NewVirtualCard creates a card record in the pending state.
func NewVirtualCard(id, userID, providerCardID string) (*VirtualCard, error) {
	if id == "" {
		return nil, ErrInvalidID
	}
	if userID == "" {
		return nil, ErrUserIDRequired
	}
	if providerCardID == "" {
		return nil, ErrProviderCardIDRequired
	}

	return &VirtualCard{
		id:             id,
		userID:         userID,
		providerCardID: providerCardID,
		status:         StatusPending,
		createdAt:      time.Now().UTC(),
	}, nil
}

// ReconstituteVirtualCard rebuilds a card loaded from storage.
func ReconstituteVirtualCard(
	id, userID, providerCardID, status, last4 string,
	createdAt time.Time,
	updatedAt *time.Time,
) (*VirtualCard, error) {
	if id == "" {
		return nil, ErrInvalidID
	}
	if userID == "" {
		return nil, ErrUserIDRequired
	}
	if providerCardID == "" {
		return nil, ErrProviderCardIDRequired
	}
	parsedStatus, err := ParseStatus(status)
	if err != nil {
		return nil, err
	}

	card := &VirtualCard{
		id:             id,
		userID:         userID,
		providerCardID: providerCardID,
		status:         parsedStatus,
		createdAt:      createdAt,
		updatedAt:      updatedAt,
	}
	if last4 != "" {
		if err := card.SetLast4(last4); err != nil {
			return nil, err
		}
	}
	return card, nil
}

func (c *VirtualCard) ID() string             { return c.id }
func (c *VirtualCard) UserID() string         { return c.userID }
func (c *VirtualCard) ProviderCardID() string { return c.providerCardID }
func (c *VirtualCard) Status() Status         { return c.status }
func (c *VirtualCard) Last4() string          { return c.last4 }
func (c *VirtualCard) CreatedAt() time.Time   { return c.createdAt }
func (c *VirtualCard) UpdatedAt() *time.Time  { return c.updatedAt }

// IsValidLast4 reports whether last4 is exactly four ASCII digits.
func IsValidLast4(last4 string) bool {
	if len(last4) != 4 {
		return false
	}
	for _, ch := range last4 {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

// SetLast4 stores the last four card digits. An empty value clears them.
func (c *VirtualCard) SetLast4(last4 string) error {
	if last4 == "" {
		c.last4 = ""
		return nil
	}
	if !IsValidLast4(last4) {
		return ErrInvalidLast4
	}
	c.last4 = last4
	return nil
}

func (c *VirtualCard) touch() {
	now := time.Now().UTC()
	c.updatedAt = &now
}

// SyncStatus copies a valid provider status into the card.
func (c *VirtualCard) SyncStatus(status Status) error {
	if !status.IsValid() {
		return ErrInvalidStatus
	}
	if c.status == status {
		return nil
	}
	c.status = status
	c.touch()
	return nil
}

func (c *VirtualCard) Freeze() error {
	if c.status == StatusFailed || c.status == StatusClosed {
		return ErrInvalidStatusTransition
	}
	if c.status == StatusFrozen {
		return nil
	}
	c.status = StatusFrozen
	c.touch()
	return nil
}

func (c *VirtualCard) Unfreeze() error {
	if c.status == StatusFailed || c.status == StatusClosed || c.status == StatusPending {
		return ErrInvalidStatusTransition
	}
	if c.status == StatusActive {
		return nil
	}
	c.status = StatusActive
	c.touch()
	return nil
}

func (c *VirtualCard) Fail() error {
	if c.status == StatusClosed || c.status == StatusFailed {
		return nil
	}
	c.status = StatusFailed
	c.touch()
	return nil
}

func (c *VirtualCard) Close() error {
	if c.status == StatusClosed {
		return ErrInvalidStatusTransition
	}
	c.status = StatusClosed
	c.touch()
	return nil
}
