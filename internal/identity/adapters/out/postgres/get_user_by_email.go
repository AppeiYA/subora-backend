package identitypostgres

import (
	"context"

	"github.com/AppeiYA/subora-backend/internal/identity/adapters/out/postgres/models"
	"github.com/AppeiYA/subora-backend/internal/identity/domain"
	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/db"
)

var getUserByEmailQuery = `
	SELECT id, name, email, password_hash, status, created_at, updated_at
	FROM users
	WHERE LOWER(email) = LOWER($1)
`

func (r *UserRepository) GetUserByEmail(ctx context.Context, email *shareddomain.Email) (*domain.User, error) {
	var userModel models.UserModel
	err := r.repository.Executor(ctx).GetContext(ctx, &userModel, getUserByEmailQuery, email.Value())
	if err != nil {
		if db.IsNotFound(err) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return userModel.ToDomain()
}
