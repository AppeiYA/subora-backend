package jwtadapter

import (
	"fmt"

	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

// Sentinel errors returned by the access-token service. They are
// *customerrors.CustomError values, so the transport layer maps them onto
// HTTP status codes and callers can match them with errors.Is.
var (
	ErrInvalidToken            = customerrors.NewUnauthorizedError("invalid token")
	ErrExpiredToken            = customerrors.NewUnauthorizedError("token expired")
	ErrMalformedToken          = customerrors.NewUnauthorizedError("malformed token")
	ErrInvalidTokenSignature   = customerrors.NewUnauthorizedError("invalid token signature")
	ErrUnexpectedSigningMethod = customerrors.NewUnauthorizedError("unexpected signing method")
	ErrInvalidTokenModel       = customerrors.NewInternalServerError("token model must include a user id")
)

func signTokenError(err error) error {
	return customerrors.NewInternalServerError(
		fmt.Sprintf("failed to sign token: %v", err),
	)
}
