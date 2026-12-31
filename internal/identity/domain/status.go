package domain

import customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"

var (
	ErrInvalidStatus = customerrors.NewBadRequestError("Invalid status")
)

type Status string

const (
	ACTIVE   Status = "active"
	INACTIVE Status = "inactive"
)

func (s Status) IsValid() bool {
	return s == ACTIVE || s == INACTIVE
}

func NewStatus(value string) (Status, error) {
	s := Status(value)
	if !s.IsValid() {
		return "", ErrInvalidStatus
	}
	return s, nil
}

func (s Status) Value() string {
	return string(s)
}
