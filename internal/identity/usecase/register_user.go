package usecase

import (
	"context"
	"errors"

	"github.com/AppeiYA/subora-backend/internal/identity/domain"
	identityin "github.com/AppeiYA/subora-backend/internal/identity/ports/in"
	identityout "github.com/AppeiYA/subora-backend/internal/identity/ports/out"
	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

var ErrUserAlreadyExists = customerrors.NewConflictError("user with this email already exists")

type RegisterUserUsecase struct {
	userRepo       identityout.UsersRepository
	passwordHasher identityout.PasswordHasher
	idGenerator    identityout.IDGenerator
}

func NewRegisterUserUsecase(
	userRepo identityout.UsersRepository,
	passwordHasher identityout.PasswordHasher,
	idGenerator identityout.IDGenerator,
) *RegisterUserUsecase {
	return &RegisterUserUsecase{
		userRepo:       userRepo,
		passwordHasher: passwordHasher,
		idGenerator:    idGenerator,
	}
}

func (u *RegisterUserUsecase) Execute(ctx context.Context, dto identityin.RegisterUserDTO) (*identityin.RegisterUserResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	email, err := shareddomain.NewEmail(dto.Email)
	if err != nil {
		return nil, err
	}

	existingUser, err := u.userRepo.GetUserByEmail(ctx, email)
	if err != nil {
		var custErr *customerrors.CustomError
		const notFound = 404
		if !errors.As(err, &custErr) || custErr.Code != notFound {
			return nil, err
		}
	}
	if existingUser != nil {
		return nil, ErrUserAlreadyExists
	}

	userID, err := u.idGenerator.GenerateID(domain.UserIDPrefix)
	if err != nil {
		return nil, err
	}

	validPass, err := domain.NewPassword(dto.Password)
	if err != nil {
		return nil, err
	}

	hashedPassword, err := u.passwordHasher.HashPassword(validPass.Value())
	if err != nil {
		return nil, err
	}

	passHash, err := domain.NewPasswordHash(hashedPassword)
	if err != nil {
		return nil, err
	}

	user, err := domain.NewUser(userID, dto.Name, email, passHash)
	if err != nil {
		return nil, err
	}

	if err := u.userRepo.SaveUser(ctx, user); err != nil {
		if errors.Is(err, domain.ErrEmailAlreadyExists) {
			return nil, ErrUserAlreadyExists
		}
		return nil, err
	}

	return &identityin.RegisterUserResponse{
		ID:    user.ID(),
		Name:  user.Name().Value(),
		Email: user.Email().Value(),
	}, nil
}
