package customerrors

import "net/http"

type CustomError struct {
	Message string
	Code    int
	// RetryAfterSeconds is sent as the Retry-After header when it is positive.
	RetryAfterSeconds int
}

func (e *CustomError) Error() string {
	return e.Message
}

func NewCustomError(message string, code int) *CustomError {
	return &CustomError{
		Message: message,
		Code:    code,
	}
}

// NewRetryAfterError is a custom error that also tells the client how many
// seconds to wait before retrying.
func NewRetryAfterError(message string, code, retryAfterSeconds int) *CustomError {
	return &CustomError{
		Message:           message,
		Code:              code,
		RetryAfterSeconds: retryAfterSeconds,
	}
}

func NewNotFoundError(message string) *CustomError {
	return &CustomError{
		Message: message,
		Code:    http.StatusNotFound,
	}
}

func NewBadRequestError(message string) *CustomError {
	return &CustomError{
		Message: message,
		Code:    http.StatusBadRequest,
	}
}

func NewInternalServerError(message string) *CustomError {
	return &CustomError{
		Message: message,
		Code:    http.StatusInternalServerError,
	}
}

func NewUnauthorizedError(message string) *CustomError {
	return &CustomError{
		Message: message,
		Code:    http.StatusUnauthorized,
	}
}

func NewForbiddenError(message string) *CustomError {
	return &CustomError{
		Message: message,
		Code:    http.StatusForbidden,
	}
}

func NewConflictError(message string) *CustomError {
	return &CustomError{
		Message: message,
		Code:    http.StatusConflict,
	}
}
