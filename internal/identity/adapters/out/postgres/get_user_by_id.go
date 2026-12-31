package identitypostgres

import (
	"context"

	"github.com/AppeiYA/subora-backend/internal/identity/adapters/out/postgres/models"
	"github.com/AppeiYA/subora-backend/internal/identity/domain"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/db"
)

var getUserByIDQuery = `
	SELECT id, name, email, password_hash, status, created_at, updated_at
	FROM users
	WHERE id = $1
`

func (r *UserRepository) GetUserByID(ctx context.Context, id string) (*domain.User, error) {
	var userModel models.UserModel
	err := r.repository.Executor(ctx).GetContext(ctx, &userModel, getUserByIDQuery, id)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return userModel.ToDomain()
}
