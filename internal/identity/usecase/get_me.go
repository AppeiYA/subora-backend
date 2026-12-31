package usecase

import (
	"context"

	"github.com/AppeiYA/subora-backend/internal/identity/domain"
	identityin "github.com/AppeiYA/subora-backend/internal/identity/ports/in"
	identityout "github.com/AppeiYA/subora-backend/internal/identity/ports/out"
)

type GetMeUsecase struct {
	userRepo identityout.UsersRepository
}

func NewGetMeUsecase(userRepo identityout.UsersRepository) *GetMeUsecase {
	return &GetMeUsecase{
		userRepo: userRepo,
	}
}

func (uc *GetMeUsecase) Execute(ctx context.Context, userID string) (*identityin.UserResponse, error) {
	user, err := uc.userRepo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	if !user.IsActive() {
		return nil, domain.ErrInactiveUser
	}

	return &identityin.UserResponse{
		ID:        user.ID(),
		Name:      user.Name().Value(),
		Email:     user.Email().Value(),
		CreatedAt: user.CreatedAt(),
		UpdatedAt: user.UpdatedAt(),
	}, nil
}
