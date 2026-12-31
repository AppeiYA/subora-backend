package domain

import (
	"strings"

	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

var (
	ErrNameRequired = customerrors.NewBadRequestError("name is required")
	ErrNameTooShort = customerrors.NewBadRequestError("name is too short")
	ErrNameTooLong  = customerrors.NewBadRequestError("name is too long")
)

type Name struct {
	value string
}

func NewName(value string) (*Name, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, ErrNameRequired
	}
	if len(value) < 2 {
		return nil, ErrNameTooShort
	}
	if len(value) > 100 {
		return nil, ErrNameTooLong
	}
	return &Name{value: value}, nil
}

func (n *Name) Value() string {
	return n.value
}
