package identityin

import "context"

type RegisterUserDTO struct {
	Name     string
	Email    string
	Password string
}

type RegisterUserResponse struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type RegisterUserUseCaseInt interface {
	// Execute registers the user and returns the public user fields.
	Execute(ctx context.Context, dto RegisterUserDTO) (*RegisterUserResponse, error)
}
