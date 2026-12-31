package identitypostgres

import (
	"context"

	"github.com/AppeiYA/subora-backend/internal/identity/adapters/out/postgres/models"
	"github.com/AppeiYA/subora-backend/internal/identity/domain"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/db"
)

var saveUserQuery = `
	INSERT INTO users (id, name, email, password_hash, status, created_at, updated_at)
	VALUES (:id, :name, :email, :password_hash, :status, :created_at, :updated_at)
`

func (r *UserRepository) SaveUser(ctx context.Context, user *domain.User) error {
	_, err := r.repository.Executor(ctx).NamedExecContext(ctx, saveUserQuery, models.FromDomain(user))
	if err != nil {
		if db.IsUniqueViolation(err) {
			return domain.ErrEmailAlreadyExists
		}
		return err
	}
	return nil
}
