package usecase

import (
	"context"

	"github.com/AppeiYA/subora-backend/internal/identity/domain"
	identityin "github.com/AppeiYA/subora-backend/internal/identity/ports/in"
	identityout "github.com/AppeiYA/subora-backend/internal/identity/ports/out"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

type RefreshTokenUsecase struct {
	accessTokenService    identityout.AccessTokenService
	refreshSessionRepo    identityout.RefreshSessionRepository
	refreshTokenGenerator identityout.RefreshTokenGenerator
	userRepo              identityout.UsersRepository
}

func NewRefreshTokenUsecase(
	accessTokenService identityout.AccessTokenService,
	refreshSessionRepo identityout.RefreshSessionRepository,
	refreshTokenGenerator identityout.RefreshTokenGenerator,
	userRepo identityout.UsersRepository,
) *RefreshTokenUsecase {
	return &RefreshTokenUsecase{
		accessTokenService:    accessTokenService,
		refreshSessionRepo:    refreshSessionRepo,
		refreshTokenGenerator: refreshTokenGenerator,
		userRepo:              userRepo,
	}
}

// Execute rotates a refresh token: the presented token is atomically consumed
// and replaced, and a new access token is issued.
func (u *RefreshTokenUsecase) Execute(
	ctx context.Context,
	req identityin.RefreshTokenRequest,
) (*identityin.TokenResponse, error) {
	if req.RefreshToken == "" {
		return nil, customerrors.NewBadRequestError("refresh token is required")
	}

	newRefreshToken, err := u.refreshTokenGenerator.Generate()
	if err != nil {
		return nil, err
	}

	session, err := u.refreshSessionRepo.Rotate(
		ctx,
		u.refreshTokenGenerator.Hash(req.RefreshToken),
		u.refreshTokenGenerator.Hash(newRefreshToken),
	)
	if err != nil {
		return nil, err
	}

	user, err := u.userRepo.GetUserByID(ctx, session.UserID)
	if err != nil {
		return nil, err
	}

	if !user.IsActive() {
		return nil, domain.ErrInactiveUser
	}

	access, err := u.accessTokenService.GenerateAccessToken(
		ctx,
		&identityout.TokenModel{
			ID:    session.UserID,
			Email: user.Email().Value(),
		},
	)
	if err != nil {
		return nil, err
	}

	return newTokenResponse(access, newRefreshToken), nil
}
