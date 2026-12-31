package identityout

import (
	"context"

	"github.com/AppeiYA/subora-backend/internal/identity/domain"
	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
)

type UsersRepository interface {
	SaveUser(ctx context.Context, user *domain.User) error
	GetUserByEmail(ctx context.Context, email *shareddomain.Email) (*domain.User, error)
	GetUserByID(ctx context.Context, id string) (*domain.User, error)
}
