package identitymocks

import (
	"context"

	"github.com/AppeiYA/subora-backend/internal/identity/domain"
	identityout "github.com/AppeiYA/subora-backend/internal/identity/ports/out"
	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

type MockUsersRepository struct {
	SaveUserFunc       func(ctx context.Context, user *domain.User) error
	GetUserByEmailFunc func(ctx context.Context, email *shareddomain.Email) (*domain.User, error)
	GetUserByIDFunc    func(ctx context.Context, id string) (*domain.User, error)
}

func NewMockUsersRepository() *MockUsersRepository {
	return &MockUsersRepository{
		SaveUserFunc: func(ctx context.Context, user *domain.User) error {
			return nil
		},
		GetUserByEmailFunc: func(ctx context.Context, email *shareddomain.Email) (*domain.User, error) {
			return nil, customerrors.NewNotFoundError("user not found")
		},
		GetUserByIDFunc: func(ctx context.Context, id string) (*domain.User, error) {
			return nil, customerrors.NewNotFoundError("user not found")
		},
	}
}

func (m *MockUsersRepository) SaveUser(ctx context.Context, user *domain.User) error {
	return m.SaveUserFunc(ctx, user)
}

func (m *MockUsersRepository) GetUserByEmail(ctx context.Context, email *shareddomain.Email) (*domain.User, error) {
	return m.GetUserByEmailFunc(ctx, email)
}

func (m *MockUsersRepository) GetUserByID(ctx context.Context, id string) (*domain.User, error) {
	return m.GetUserByIDFunc(ctx, id)
}

var _ identityout.UsersRepository = (*MockUsersRepository)(nil)
