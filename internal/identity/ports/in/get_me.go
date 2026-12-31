package identityin

import (
	"context"
	"time"
)

type UserResponse struct {
	ID        string
	Name      string
	Email     string
	CreatedAt time.Time
	UpdatedAt *time.Time
}

type GetMeUsecaseInt interface {
	Execute(ctx context.Context, userID string) (*UserResponse, error)
}
