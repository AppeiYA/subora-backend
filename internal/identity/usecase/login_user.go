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

var ErrInvalidCredentials = customerrors.NewUnauthorizedError("invalid email or password")

type LoginUserUsecase struct {
	userRepository        identityout.UsersRepository
	accessTokenService    identityout.AccessTokenService
	refreshSessionRepo    identityout.RefreshSessionRepository
	refreshTokenGenerator identityout.RefreshTokenGenerator
	passwordHasher        identityout.PasswordHasher
	dummyPasswordHash     string
}

func NewLoginUserUsecase(
	userRepository identityout.UsersRepository,
	accessTokenService identityout.AccessTokenService,
	refreshSessionRepo identityout.RefreshSessionRepository,
	refreshTokenGenerator identityout.RefreshTokenGenerator,
	passwordHasher identityout.PasswordHasher,
) *LoginUserUsecase {
	dummyPasswordHash, _ := passwordHasher.HashPassword("DummyPassword123$")
	return &LoginUserUsecase{
		userRepository:        userRepository,
		accessTokenService:    accessTokenService,
		refreshSessionRepo:    refreshSessionRepo,
		refreshTokenGenerator: refreshTokenGenerator,
		passwordHasher:        passwordHasher,
		dummyPasswordHash:     dummyPasswordHash,
	}
}

func (u *LoginUserUsecase) Execute(ctx context.Context, req identityin.LoginUserRequest) (*identityin.TokenResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	email, err := shareddomain.NewEmail(req.Email)
	if err != nil {
		return nil, err
	}

	password, err := domain.NewPassword(req.Password)
	if err != nil {
		return nil, ErrInvalidCredentials
	}

	user, err := u.userRepository.GetUserByEmail(ctx, email)
	if err != nil {
		var custErr *customerrors.CustomError
		const notFound = 404
		if errors.As(err, &custErr) && custErr.Code == notFound {
			_ = u.passwordHasher.ComparePassword(u.dummyPasswordHash, password.Value())
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}

	if !user.IsActive() {
		_ = u.passwordHasher.ComparePassword(user.PasswordHash().Value(), password.Value())
		return nil, ErrInvalidCredentials
	}

	if err := u.passwordHasher.ComparePassword(user.PasswordHash().Value(), password.Value()); err != nil {
		return nil, ErrInvalidCredentials
	}

	access, err := u.accessTokenService.GenerateAccessToken(ctx, &identityout.TokenModel{
		ID:    user.ID(),
		Email: user.Email().Value(),
	})
	if err != nil {
		return nil, err
	}

	refreshToken, err := u.refreshTokenGenerator.Generate()
	if err != nil {
		return nil, err
	}

	if err := u.refreshSessionRepo.Create(ctx, user.ID(), u.refreshTokenGenerator.Hash(refreshToken)); err != nil {
		return nil, err
	}

	return newTokenResponse(access, refreshToken), nil
}
