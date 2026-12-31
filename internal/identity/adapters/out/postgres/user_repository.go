package identitypostgres

import (
	identityout "github.com/AppeiYA/subora-backend/internal/identity/ports/out"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/db"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

var ErrUserNotFound = customerrors.NewNotFoundError("user not found")

type UserRepository struct {
	repository db.Repository
}

func NewUserRepository(repository db.Repository) *UserRepository {
	return &UserRepository{
		repository: repository,
	}
}

var _ identityout.UsersRepository = (*UserRepository)(nil)
